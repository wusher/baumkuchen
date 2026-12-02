package main

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

func read(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// The header stays at the top on every page, from the stylesheet alone, with a
// solid ground, above the text and below the lightbox. The rendered-browser
// check is scripts/sticky-browser.mjs; this keeps the source from losing it.
func TestTheHeaderIsStickyWithASolidGroundBelowTheLightbox(t *testing.T) {
	css := read(t, "static/style.css")
	m := regexp.MustCompile(`(?s)\nheader\.site \{(.*?)\n\}`).FindStringSubmatch(css)
	if m == nil {
		t.Fatal("no header.site rule in static/style.css")
	}
	rule := m[1]
	for _, want := range []string{"position: sticky", "top: 0", "background: var(--paper)"} {
		if !strings.Contains(rule, want) {
			t.Errorf("header.site lacks %q", want)
		}
	}
	z := regexp.MustCompile(`z-index: (\d+)`).FindStringSubmatch(rule)
	if z == nil || z[1] == "0" || len(z[1]) > 2 {
		t.Errorf("the header needs a z-index above the text and below the lightbox (100), got %v", z)
	}
	if !strings.Contains(css, "scroll-padding-top") || !strings.Contains(css, "var(--stick") {
		t.Error("a link to a place in the page must stop below the sticky header (scroll-padding-top)")
	}
}

// The slider has one home in the post and no second copy anywhere: the script
// moves the one node into a dock it makes on the header, so the layout carries
// no empty slot and the page holds one #range.
func TestTheSliderIsMovedNotCopied(t *testing.T) {
	post := read(t, "templates/post.html")
	if strings.Count(post, `id="range"`) != 1 || !strings.Contains(post, `id="depth-home"`) {
		t.Error("post.html must hold one #range, inside the place #depth-home")
	}
	if strings.Contains(read(t, "templates/layout.html"), "dock") {
		t.Error("the header carries no slot: the script makes the dock, only on a post with a slider")
	}
	js := read(t, "static/app.js")
	for _, want := range []string{
		"dock.appendChild(depth)",
		"home.appendChild(depth)",
		"new IntersectionObserver",
		"if (!header || !dock || pressed || moving || want === docked) return;",
		"document.addEventListener('pointerdown'",
		"document.fonts.ready.then(function () {\n      dock.appendChild(depth)",
	} {
		if !strings.Contains(js, want) {
			t.Errorf("static/app.js lacks %q", want)
		}
	}
	if strings.Contains(js, "cloneNode") {
		t.Error("the slider is never copied")
	}
}
