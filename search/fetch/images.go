package fetch

import (
	"net/url"
	"strconv"
	"strings"
	"unicode/utf8"

	"golang.org/x/net/html"
)

// Image is a picture the page's content shows, at the largest size the
// page offers for it. Width and Height are what the markup declares, zero
// when it declares nothing.
type Image struct {
	URL     string
	Alt     string
	Caption string
	Width   int
	Height  int
}

const (
	maxImages       = 64
	maxImageTextLen = 300
)

// srcAttrs are read in order: lazy loaders keep the real address in a data
// attribute and put a placeholder in src.
var srcAttrs = []string{"data-src", "data-lazy-src", "data-original", "data-url", "src"}

var srcsetAttrs = []string{"data-srcset", "data-lazy-srcset", "srcset"}

func collectImages(n *html.Node, page *url.URL) []Image {
	var out []Image
	seen := map[string]bool{}
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if len(out) >= maxImages {
			return
		}
		if n.Type == html.ElementNode && n.Data == "img" {
			if img, ok := readImage(n, page); ok && !seen[img.URL] {
				seen[img.URL] = true
				out = append(out, img)
			}
			return
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(n)
	return out
}

func readImage(n *html.Node, page *url.URL) (Image, bool) {
	img := Image{
		Alt:    clip(collapse(attr(n, "alt"))),
		Width:  dimension(attr(n, "width")),
		Height: dimension(attr(n, "height")),
	}
	src := ""
	for _, a := range srcAttrs {
		if v := strings.TrimSpace(attr(n, a)); v != "" && !strings.HasPrefix(v, "data:") {
			src = v
			break
		}
	}
	best, bestW := "", 0
	for _, set := range candidateSets(n) {
		if u, w := largest(set); u != "" && (best == "" || w > bestW) {
			best, bestW = u, w
		}
	}
	if best != "" {
		if bestW > 0 {
			if img.Width > 0 && img.Height > 0 {
				img.Height = img.Height * bestW / img.Width
			} else {
				img.Height = 0
			}
			img.Width = bestW
		}
		src = best
	}
	abs, ok := resolveImage(src, page)
	if !ok {
		return Image{}, false
	}
	img.URL = abs
	img.Caption = figureCaption(n)
	return img, true
}

// candidateSets gathers the srcset lists of the image and of the <source>
// elements of an enclosing <picture>.
func candidateSets(n *html.Node) []string {
	var sets []string
	for _, a := range srcsetAttrs {
		if v := strings.TrimSpace(attr(n, a)); v != "" {
			sets = append(sets, v)
			break
		}
	}
	if p := n.Parent; p != nil && p.Type == html.ElementNode && p.Data == "picture" {
		for c := p.FirstChild; c != nil; c = c.NextSibling {
			if c.Type != html.ElementNode || c.Data != "source" {
				continue
			}
			for _, a := range srcsetAttrs {
				if v := strings.TrimSpace(attr(c, a)); v != "" {
					sets = append(sets, v)
					break
				}
			}
		}
	}
	return sets
}

// largest picks the widest candidate of a srcset. A density descriptor
// ("2x") ranks against others of its kind but declares no width.
func largest(srcset string) (string, int) {
	best, bestW, bestX := "", 0, 0.0
	for _, part := range strings.Split(srcset, ",") {
		fields := strings.Fields(part)
		if len(fields) == 0 || strings.HasPrefix(fields[0], "data:") {
			continue
		}
		w, x := 0, 1.0
		if len(fields) > 1 {
			d := fields[1]
			switch {
			case strings.HasSuffix(d, "w"):
				w, _ = strconv.Atoi(strings.TrimSuffix(d, "w"))
			case strings.HasSuffix(d, "x"):
				x, _ = strconv.ParseFloat(strings.TrimSuffix(d, "x"), 64)
			}
		}
		if best == "" || w > bestW || (w == bestW && x > bestX) {
			best, bestW, bestX = fields[0], w, x
		}
	}
	return best, bestW
}

func resolveImage(src string, page *url.URL) (string, bool) {
	if src == "" {
		return "", false
	}
	ref, err := url.Parse(src)
	if err != nil {
		return "", false
	}
	if page != nil {
		ref = page.ResolveReference(ref)
	}
	if ref.Scheme != "http" && ref.Scheme != "https" || ref.Host == "" {
		return "", false
	}
	return ref.String(), true
}

func figureCaption(n *html.Node) string {
	for p := n.Parent; p != nil; p = p.Parent {
		if p.Type != html.ElementNode || p.Data != "figure" {
			continue
		}
		var caption string
		var find func(*html.Node)
		find = func(c *html.Node) {
			if caption != "" {
				return
			}
			if c.Type == html.ElementNode && c.Data == "figcaption" {
				caption = clip(collapse(renderText(c)))
				return
			}
			for k := c.FirstChild; k != nil; k = k.NextSibling {
				find(k)
			}
		}
		find(p)
		return caption
	}
	return ""
}

func dimension(v string) int {
	n, err := strconv.Atoi(strings.TrimSuffix(strings.TrimSpace(v), "px"))
	if err != nil || n < 0 {
		return 0
	}
	return n
}

func collapse(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

func clip(s string) string {
	if utf8.RuneCountInString(s) <= maxImageTextLen {
		return s
	}
	return string([]rune(s)[:maxImageTextLen])
}
