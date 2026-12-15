package search

import (
	"context"
	"net/url"
	"sort"
	"strings"
	"time"
)

// rrfK dampens the weight of top ranks in Merge's fusion. 60 is the value
// from the original reciprocal-rank-fusion paper and the usual default.
const rrfK = 60.0

// Merge runs query q against every provider concurrently and fuses their
// ranked result lists with reciprocal rank fusion, deduplicated by URL.
//
// Raw scores are not comparable across providers or categories — SearXNG's
// web category peaks around 4.0 where its academic engines cap at 1.0, and a
// commercial API scores on its own scale entirely. Concatenating and sorting
// by score buries whichever provider scores lowest. Ranks are scale-free, so
// the head of every list survives, and a URL returned by more than one
// provider is promoted.
//
// deadline bounds how long Merge waits for every provider. A provider still
// running past it is dropped from this response and Response.Partial is set,
// so one slow backend does not hold up the others.
func Merge(ctx context.Context, providers []Provider, q Query, deadline time.Duration) (*Response, error) {
	type outcome struct {
		priority int
		res      *Response
		err      error
	}
	done := make(chan outcome, len(providers))
	for i, p := range providers {
		go func(i int, p Provider) {
			res, err := p.Search(ctx, q)
			done <- outcome{priority: i, res: res, err: err}
		}(i, p)
	}

	timer := time.NewTimer(deadline)
	defer timer.Stop()

	// lists is indexed by the provider's position, so the fusion reads them
	// in priority order whatever order they arrived in.
	lists := make([][]Result, len(providers))
	answered := 0
	var firstErr error
	for range providers {
		select {
		case out := <-done:
			if out.err != nil {
				firstErr = out.err
				continue
			}
			lists[out.priority] = out.res.Results
			answered++
		case <-timer.C:
			if answered == 0 {
				// Nothing to show yet: a slow answer beats an empty one.
				out := <-done
				if out.err != nil {
					return nil, out.err
				}
				lists[out.priority] = out.res.Results
			}
			return &Response{
				Query:   q.Text,
				Results: fuseByRank(lists, q.Limit),
				Partial: true,
			}, nil
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	if answered == 0 {
		return nil, firstErr
	}

	return &Response{
		Query:   q.Text,
		Results: fuseByRank(lists, q.Limit),
		Partial: answered < len(providers),
	}, nil
}

// fuseByRank reads lists in provider priority order (index 0 first), so a
// URL several providers return keeps the fields of the highest-priority one
// and takes the others' only where it has none. One page under http and
// https, with or without www or a trailing slash, counts once,
// and equal scores rank by that provider's priority, then by URL: the same
// inputs give the same output whichever provider answered first.
func fuseByRank(lists [][]Result, limit int) []Result {
	scores := make(map[string]float64)
	best := make(map[string]Result)
	priority := make(map[string]int)
	order := make([]string, 0)

	for p, list := range lists {
		for rank, r := range list {
			k := sameURL(r.URL)
			if kept, known := best[k]; !known {
				best[k] = r
				priority[k] = p
				order = append(order, k)
			} else {
				best[k] = fillGaps(kept, r)
			}
			scores[k] += 1.0 / (rrfK + float64(rank+1))
		}
	}

	sort.Slice(order, func(i, j int) bool {
		a, b := order[i], order[j]
		if scores[a] != scores[b] {
			return scores[a] > scores[b]
		}
		if priority[a] != priority[b] {
			return priority[a] < priority[b]
		}
		return a < b
	})

	if limit > 0 && len(order) > limit {
		order = order[:limit]
	}
	fused := make([]Result, 0, len(order))
	for _, u := range order {
		r := best[u]
		r.Score = scores[u]
		fused = append(fused, r)
	}
	return fused
}

// sameURL is the key under which two addresses of one page meet: scheme,
// a leading www., a trailing slash and the fragment do not tell pages apart.
func sameURL(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return raw
	}
	host := strings.TrimPrefix(strings.ToLower(u.Host), "www.")
	path := strings.TrimSuffix(u.EscapedPath(), "/")
	key := host + path
	if u.RawQuery != "" {
		key += "?" + u.RawQuery
	}
	return key
}

func fillGaps(kept, other Result) Result {
	if strings.HasPrefix(kept.URL, "http://") && strings.HasPrefix(other.URL, "https://") {
		kept.URL = other.URL
	}
	if kept.Description == "" {
		kept.Description = other.Description
	}
	if kept.Thumbnail == "" {
		kept.Thumbnail = other.Thumbnail
	}
	if kept.OpenGraph == nil {
		kept.OpenGraph = other.OpenGraph
	}
	return kept
}
