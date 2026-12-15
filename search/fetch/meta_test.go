package fetch

import (
	"net/url"
	"strings"
	"testing"

	"golang.org/x/net/html"

	"github.com/lalternativefabrique/searchkit/search"
)

func metaOf(t *testing.T, page, doc string) *search.OpenGraph {
	t.Helper()
	n, err := html.Parse(strings.NewReader(doc))
	if err != nil {
		t.Fatal(err)
	}
	u, _ := url.Parse(page)
	return pageMeta(n, u)
}

func TestPageMetaPrefersOpenGraph(t *testing.T) {
	got := metaOf(t, "https://cuisine.fr/garbure", `<html><head>
		<meta name="description" content="Plain description">
		<meta property="og:description" content="Open Graph description">
		<meta property="og:title" content="La garbure">
		<meta property="og:image" content="/img/garbure.jpg">
		<meta property="og:site_name" content="Cuisine">
		<meta property="og:type" content="article">
		</head><body><p>texte</p></body></html>`)
	want := search.OpenGraph{
		Title:       "La garbure",
		Description: "Open Graph description",
		Image:       "https://cuisine.fr/img/garbure.jpg",
		SiteName:    "Cuisine",
		Type:        "article",
	}
	if got == nil || *got != want {
		t.Fatalf("meta = %+v, want %+v", got, want)
	}
}

func TestPageMetaFallsBackToPlainDescriptionAndTwitter(t *testing.T) {
	got := metaOf(t, "https://1ness.fr/", `<html><head>
		<meta name="Description" content="Oneness Records, disquaire à Nantes">
		<meta name="twitter:image" content="https://cdn.1ness.fr/logo.png">
		</head><body></body></html>`)
	if got == nil || got.Description != "Oneness Records, disquaire à Nantes" || got.Image != "https://cdn.1ness.fr/logo.png" {
		t.Fatalf("meta = %+v", got)
	}
}

func TestPageMetaIgnoresBodyTagsAndUnsafeImages(t *testing.T) {
	got := metaOf(t, "https://a.fr/", `<html><head>
		<meta property="og:image" content="javascript:alert(1)">
		</head><body><meta name="description" content="from the body"></body></html>`)
	if got != nil {
		t.Fatalf("meta = %+v, want nil", got)
	}
}
