package fetch

import (
	"net/url"
	"strings"

	"golang.org/x/net/html"

	"github.com/lalternativefabrique/searchkit/search"
)

// pageMeta reads what a page says about itself in its <meta> tags:
// OpenGraph first, then the plain description and Twitter's card, which
// many small sites set without OpenGraph. Nil when the page says nothing.
func pageMeta(doc *html.Node, page *url.URL) *search.OpenGraph {
	tags := map[string]string{}
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode && n.Data == "meta" {
			key := strings.ToLower(strings.TrimSpace(attr(n, "property")))
			if key == "" {
				key = strings.ToLower(strings.TrimSpace(attr(n, "name")))
			}
			if val := strings.TrimSpace(attr(n, "content")); key != "" && val != "" {
				if _, seen := tags[key]; !seen {
					tags[key] = val
				}
			}
		}
		if n.Type == html.ElementNode && n.Data == "body" {
			return
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(doc)
	first := func(keys ...string) string {
		for _, k := range keys {
			if v := tags[k]; v != "" {
				return v
			}
		}
		return ""
	}
	og := &search.OpenGraph{
		Title:       first("og:title", "twitter:title"),
		Description: first("og:description", "description", "twitter:description"),
		Image:       absolute(page, first("og:image", "og:image:url", "og:image:secure_url", "twitter:image", "twitter:image:src")),
		SiteName:    first("og:site_name", "application-name"),
		Type:        first("og:type"),
	}
	if *og == (search.OpenGraph{}) {
		return nil
	}
	return og
}

func absolute(page *url.URL, ref string) string {
	if ref == "" {
		return ""
	}
	u, err := page.Parse(ref)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return ""
	}
	return u.String()
}
