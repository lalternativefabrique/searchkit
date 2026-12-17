package fetch

import (
	"net/url"
	"strings"
	"testing"
)

func imagesOf(t *testing.T, page, doc string) []Image {
	t.Helper()
	u, _ := url.Parse(page)
	return extract(strings.NewReader(doc), u).Images
}

func TestContentImagesKeepTheirTextAndLeaveTheChromeOut(t *testing.T) {
	got := imagesOf(t, "https://reporterre.net/article", `<html><body>
		<header><img src="/logo.png" alt="Reporterre"></header>
		<nav><img src="/menu.png" alt="menu"></nav>
		<article>
			<figure>
				<img src="/img/bassine.jpg" alt="Une mégabassine" width="800" height="450">
				<figcaption>  La réserve de  Sainte-Soline, en 2023.  </figcaption>
			</figure>
			<p>texte</p>
		</article>
		<footer><img src="/partner.png" alt="partenaire"></footer>
		</body></html>`)
	want := []Image{{
		URL:     "https://reporterre.net/img/bassine.jpg",
		Alt:     "Une mégabassine",
		Caption: "La réserve de Sainte-Soline, en 2023.",
		Width:   800,
		Height:  450,
	}}
	if len(got) != 1 || got[0] != want[0] {
		t.Fatalf("images = %+v, want %+v", got, want)
	}
}

func TestTheLargestSrcsetCandidateWinsAndScalesTheDeclaredHeight(t *testing.T) {
	got := imagesOf(t, "https://site.fr/a", `<html><body><p>
		<img src="/s.jpg" srcset="/s.jpg 400w, /l.jpg 1600w, /m.jpg 800w" width="400" height="300" alt="x">
		</p></body></html>`)
	if len(got) != 1 || got[0].URL != "https://site.fr/l.jpg" || got[0].Width != 1600 || got[0].Height != 1200 {
		t.Fatalf("images = %+v", got)
	}
}

func TestPictureSourcesAreCandidatesToo(t *testing.T) {
	got := imagesOf(t, "https://site.fr/a", `<html><body><picture>
		<source srcset="/big.webp 2000w, /mid.webp 1000w" type="image/webp">
		<img src="/small.jpg" alt="x">
		</picture></body></html>`)
	if len(got) != 1 || got[0].URL != "https://site.fr/big.webp" || got[0].Width != 2000 {
		t.Fatalf("images = %+v", got)
	}
}

func TestLazyImagesGiveTheirRealAddressNotThePlaceholder(t *testing.T) {
	got := imagesOf(t, "https://site.fr/a", `<html><body><p>
		<img src="data:image/gif;base64,R0lGOD" data-src="/real.jpg" alt="x">
		<img src="/blank.gif" data-lazy-srcset="/lazy-2x.jpg 2x, /lazy.jpg 1x" alt="y">
		</p></body></html>`)
	if len(got) != 2 || got[0].URL != "https://site.fr/real.jpg" || got[1].URL != "https://site.fr/lazy-2x.jpg" {
		t.Fatalf("images = %+v", got)
	}
}

func TestAnImageWithNoUsableAddressIsSkippedAndDuplicatesCollapse(t *testing.T) {
	got := imagesOf(t, "https://site.fr/a", `<html><body><p>
		<img alt="nothing">
		<img src="data:image/png;base64,AAAA" alt="inline">
		<img src="javascript:void(0)" alt="script">
		<img src="/a.jpg" alt="one"><img src="https://site.fr/a.jpg" alt="again">
		</p></body></html>`)
	if len(got) != 1 || got[0].URL != "https://site.fr/a.jpg" || got[0].Alt != "one" {
		t.Fatalf("images = %+v", got)
	}
}
