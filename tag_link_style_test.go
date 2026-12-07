package main

import (
	"regexp"
	"strings"
	"testing"
)

// The tag link keeps the accent and letter-spacing of the word it replaced,
// has no resting underline, and is underlined on hover and keyboard focus.
// It sits above the title link stretched over a card. The accent variable
// follows light and dark, so no colour is fixed here.
func TestTagLinkStyle(t *testing.T) {
	css := read(t, "static/style.css")

	if !regexp.MustCompile(`\.tag \{ letter-spacing: \.06em; color: var\(--accent\); \}`).MatchString(css) {
		t.Error("the .tag rule lost its accent or letter-spacing")
	}
	rest := regexp.MustCompile(`(?m)^a\.tag, \.card a\.tag \{([^}]*)\}`).FindStringSubmatch(css)
	if rest == nil || !strings.Contains(rest[1], "text-decoration: none") || !strings.Contains(rest[1], "color: var(--accent)") {
		t.Error("the tag link needs the accent and no resting underline, beating `.card a`")
	}
	hover := regexp.MustCompile(`(?m)^a\.tag:hover, a\.tag:focus-visible \{([^}]*)\}`).FindStringSubmatch(css)
	if hover == nil || !strings.Contains(hover[1], "text-decoration: underline") {
		t.Error("the tag link must be underlined on hover and keyboard focus")
	}
	if !regexp.MustCompile(`\.card a\.tag \{ position: relative; z-index: 1; \}`).MatchString(css) {
		t.Error("the card's tag link must sit above the stretched title link")
	}
}
