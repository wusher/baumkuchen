package blog

import (
	"regexp"
	"strings"
	"testing"
)

var (
	cardItem  = regexp.MustCompile(`(?s)<li class="card">.*?</li>`)
	anchorTag = regexp.MustCompile(`(?s)<(/?)a(\s[^>]*)?>`)
	hrefAttr  = regexp.MustCompile(`href="([^"]*)"`)
)

// anchorsOf reads the anchors of one card the way a browser does: an anchor
// opened inside another anchor closes the outer one first, because the page
// may never nest links. Each anchor gives its href and the text it holds.
func anchorsOf(card string) (hrefs, texts []string) {
	open := -1
	pos := 0
	for _, m := range anchorTag.FindAllStringSubmatchIndex(card, -1) {
		closing := m[3] > m[2]
		if open >= 0 {
			texts[open] += card[pos:m[0]]
			open = -1
		}
		if !closing {
			href := ""
			if h := hrefAttr.FindStringSubmatch(card[m[0]:m[1]]); h != nil {
				href = h[1]
			}
			hrefs = append(hrefs, href)
			texts = append(texts, "")
			open = len(hrefs) - 1
		}
		pos = m[1]
	}
	return hrefs, texts
}

// A link written in the lead of a card stays its own link, and the title link
// stays the link to the post. The two never nest, so the browser reads the
// card the way the page was written.
func TestCardLeadLinksStayApartFromTheTitleLink(t *testing.T) {
	cases := []struct {
		name string
		body string
	}{
		{"an ordinary linked sentence", "# T\n\n# Sentence\n\nSee [the docs](https://example.com/docs) now.\n"},
		{"a linked fallback paragraph", "# T\n\n# Short\n\nRead [the guide](https://example.com/guide) first.\n\nSecond.\n"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			// arrange
			dir := t.TempDir()
			write(t, dir, "one.md", "---\ndate: 2026-02-01\n---\n\n"+c.body)
			site := testSite(t, dir)

			// act
			card := cardItem.FindString(servedIndex(site))
			hrefs, texts := anchorsOf(card)

			// assert
			if len(hrefs) != 2 {
				t.Fatalf("the card holds %d links, want the title link and the lead link:\n%s", len(hrefs), card)
			}
			if hrefs[0] != "/post/one" || strings.TrimSpace(texts[0]) != "T" {
				t.Errorf("title link = %q %q, want /post/one with the title", hrefs[0], texts[0])
			}
			if !strings.HasPrefix(hrefs[1], "https://example.com/") || !strings.Contains(texts[1], "the ") {
				t.Errorf("lead link = %q %q, want the written link with its words", hrefs[1], texts[1])
			}
		})
	}
}
