package main

import (
	"regexp"
	"strings"
	"testing"
)

// The room between a card's title and its sentence comes from the two line
// heights, so the sentence carries one margin declaration, and no later rule
// takes it back. The measured check is scripts/card-rhythm-browser.mjs.
func TestTheCardLeadHasOneMarginAndNoRuleOverridesIt(t *testing.T) {
	css := read(t, "static/style.css")
	var margins int
	for _, m := range regexp.MustCompile(`(?m)^([^{}\n]*)\{([^{}]*)\}`).FindAllStringSubmatch(css, -1) {
		for _, sel := range strings.Split(m[1], ",") {
			if strings.TrimSpace(sel) == ".card .lead" && strings.Contains(m[2], "margin") {
				margins++
			}
		}
	}
	rule := regexp.MustCompile(`(?s)\n\.card \.lead \{(.*?)\n\}`).FindStringSubmatch(css)
	if rule == nil {
		t.Fatal("no .card .lead rule in static/style.css")
	}
	if n := len(regexp.MustCompile(`(^|[\s;])margin\s*:`).FindAllString(rule[1], -1)); n != 1 {
		t.Errorf(".card .lead has %d margin declarations, want 1", n)
	}
	if margins != 1 {
		t.Errorf("%d rules set a margin on .card .lead, want 1", margins)
	}
}
