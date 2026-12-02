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
		"header.insertBefore(dock, header.querySelector('.theme'))",
	} {
		if !strings.Contains(js, want) {
			t.Errorf("static/app.js lacks %q", want)
		}
	}
	if strings.Contains(js, "cloneNode") {
		t.Error("the slider is never copied")
	}
}

// The header is one compact row at every width, the same height docked and not:
// a fixed height from the stylesheet, 56px on a desktop and 64px on a phone,
// with the dock a part of the row and not a second one hanging under it. The
// measured check is the matrix in scripts/sticky-browser.mjs.
func TestTheHeaderIsOneCompactRowAndTheDockIsInIt(t *testing.T) {
	css := read(t, "static/style.css")
	m := regexp.MustCompile(`(?s)\nheader\.site \{(.*?)\n\}`).FindStringSubmatch(css)
	if m == nil {
		t.Fatal("no header.site rule in static/style.css")
	}
	for _, want := range []string{"--bar: 56px", "height: var(--bar)"} {
		if !strings.Contains(m[1], want) {
			t.Errorf("header.site lacks %q", want)
		}
	}
	if !strings.Contains(css, "header.site { --bar: 64px;") {
		t.Error("a phone header is 64px")
	}
	dock := regexp.MustCompile(`(?s)\n\.dock \{(.*?)\}`).FindStringSubmatch(css)
	if dock == nil || strings.Contains(dock[1], "absolute") || !strings.Contains(dock[1], "flex: 1") {
		t.Error("the dock is a flexible part of the header row, not hung under it")
	}
	if !strings.Contains(css, ".dock .track { min-width: 120px; }") {
		t.Error("the track keeps 120px in the dock")
	}
	if !regexp.MustCompile(`(?s)\.dock \.now \.wc \{ display: none; \}`).MatchString(css) {
		t.Error("the count and the time are hidden in the dock")
	}
	phone := css[strings.Index(css, "max-width: 620px"):]
	for _, want := range []string{".dock .now { display: none; }", ".theme .theme-name { display: none; }", "min-height: 2.75rem"} {
		if !strings.Contains(phone, want) {
			t.Errorf("the phone rules lack %q", want)
		}
	}
	if !strings.Contains(css, "max-width: 480px") || !strings.Contains(css, ".dock .step { display: none; }") {
		t.Error("a narrow phone gives up the step buttons to keep the track")
	}
	js := read(t, "static/app.js")
	if !strings.Contains(js, "range.title = names[i]") || strings.Contains(js, "dockHeight") {
		t.Error("the depth name stays on the slider as its title, and no height is held for a hanging dock")
	}
}

// The header ground is a little thin on every page with no script: the paper at
// 85% over an 8px blur (the webkit name too), 95% where there is no blur, and
// solid for a reader who asked for less transparency. The plain paper stays as
// the ground of a browser that cannot mix colours. The measured check is in
// scripts/sticky-browser.mjs.
func TestTheHeaderGroundIsThinWithABlurAndAFallback(t *testing.T) {
	css := read(t, "static/style.css")
	for _, want := range []string{
		"@supports (backdrop-filter: blur(1px)) or (-webkit-backdrop-filter: blur(1px))",
		"background: color-mix(in srgb, var(--paper) 85%, transparent);",
		"-webkit-backdrop-filter: blur(8px); backdrop-filter: blur(8px);",
		"@supports not ((backdrop-filter: blur(1px)) or (-webkit-backdrop-filter: blur(1px)))",
		"header.site { background: color-mix(in srgb, var(--paper) 95%, transparent); }",
		"@media (prefers-reduced-transparency: reduce)",
	} {
		if !strings.Contains(css, want) {
			t.Errorf("style.css lacks %q", want)
		}
	}
	rt := css[strings.Index(css, "@media (prefers-reduced-transparency: reduce)"):]
	rt = rt[:strings.Index(rt, "\n}\n")]
	if !strings.Contains(rt, "background: var(--paper);") || !strings.Contains(rt, "backdrop-filter: none") {
		t.Error("reduced transparency gives a solid ground and no blur")
	}
	// no script is needed: the ground is the stylesheet's, on every page
	js := read(t, "static/app.js")
	if strings.Contains(js, "scrolled") || strings.Contains(js, "backdrop") {
		t.Error("the thin ground is the stylesheet's alone, with no scroll signal")
	}
}
