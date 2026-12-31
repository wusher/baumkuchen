package blog

import (
	"strings"
	"testing"
)

func TestLLMSIndex(t *testing.T) {
	_, dir := siteWithPosts(t)
	postFile(t, dir, "projects.md", "---\ndate: 2024-01-01\npinned: true\norder: 1\n---\n", "Projects")
	write(t, dir, "recent.md", "---\ndate: 2026-02-01\n---\n# Recent\n\n# Sentence\n\nA **new** post.\n")
	site := testSite(t, dir)
	site.llmsEnabled = true
	site.title, site.description = "My blog", "A few notes."
	site.origin, site.base, site.links = "https://example.org", "/blog", LinksSlash
	recent, ok := site.store.Get("recent")
	if !ok {
		t.Fatal("missing recent post")
	}
	recent.Title = "New]\r\npost"
	body, err := site.llmsText()
	if err != nil {
		t.Fatal(err)
	}
	const want = `# My blog

> A few notes.

## Pages

- [Projects](https://example.org/blog/post/projects/): A short line about it.
- [About](https://example.org/blog/post/about/): A short line about it.

## Posts

- [New\] post](https://example.org/blog/post/recent/): A new post.
- [Open](https://example.org/blog/post/open/): A short line about it.
`
	if string(body) != want {
		t.Errorf("got:\n%s\nwant:\n%s", body, want)
	}
}

func TestLLMSOnlyPages(t *testing.T) {
	dir := t.TempDir()
	postFile(t, dir, "about.md", "---\npinned: true\n---\n", "About")
	postFile(t, dir, "hidden.md", "---\ndraft: true\n---\n", "Hidden")
	site := testSite(t, dir)
	site.llmsEnabled, site.origin = true, "https://example.org"
	body, err := site.llmsText()
	if err != nil || !strings.Contains(string(body), "## Pages") || strings.Contains(string(body), "## Posts") {
		t.Fatalf("expected only pages, got %s, %v", body, err)
	}
	site.blockRobots = true
	if body, err := site.llmsText(); err != nil || body != nil {
		t.Fatalf("expected no index with robots blocked, got %s, %v", body, err)
	}
}

func TestLLMSRequiresURL(t *testing.T) {
	if _, err := New(Config{LLMS: true}); err == nil || !strings.Contains(err.Error(), "llms") || !strings.Contains(err.Error(), "url") {
		t.Fatalf("expected a missing url error for llms, got %v", err)
	}
}
