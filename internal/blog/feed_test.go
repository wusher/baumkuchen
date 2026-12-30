package blog

import (
	"encoding/xml"
	"fmt"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestAtomFeed(t *testing.T) {
	dir := t.TempDir()
	for i := 1; i <= 20; i++ {
		postFile(t, dir, fmt.Sprintf("day%d.md", i), fmt.Sprintf("---\ndate: 2025-01-%02d\n---\n", i), "Older")
	}
	postFile(t, dir, "hidden.md", "---\ndate: 2025-02-01\ndraft: true\n---\n", "Hidden")
	postFile(t, dir, "about.md", "---\npinned: true\n---\n", "About")
	write(t, dir, "story.md", `---
date: 2025-01-21
tag: sky
---
# Sun & moon

# Sentence

A *bright* day & night.

# Long

[Older](/post/day2?a=1&b=2) [Here](#top) [Away](//example.net/page)

![Moon](/media/moon.jpg)
`)
	s := testSite(t, dir)
	s.origin, s.base, s.links = "https://example.org", "/blog", LinksSlash
	s.title, s.author, s.lang = "Day & night", "A. Writer", "de"
	s.blockRobots = true
	out := t.TempDir()
	var raw string
	for _, drafts := range []bool{false, true} {
		if _, err := s.ExportWith(out, drafts); err != nil {
			t.Fatal(err)
		}
		body := readFile(t, filepath.Join(out, "feed.xml"))
		if drafts && raw != body {
			t.Fatal("rebuilding with drafts changed the feed")
		}
		raw = body
	}
	var feed atomFeed
	if err := xml.Unmarshal([]byte(raw), &feed); err != nil {
		t.Fatal(err)
	}
	const home = "https://example.org/blog/"
	const story = home + "post/story/"
	if feed.ID != home || feed.Title != s.title || feed.Author != s.author || !strings.Contains(raw, `xml:lang="de"`) ||
		len(feed.Links) != 2 || feed.Links[0].Href != home+"feed.xml" || feed.Links[1].Href != home ||
		feed.Updated.Format(time.RFC3339) != "2025-01-21T00:00:00Z" || len(feed.Entries) != 20 {
		t.Fatalf("unexpected feed: %s", raw)
	}
	first := feed.Entries[0]
	if first.ID != story || first.Link.Href != story || first.Title != "Sun & moon" || !first.Updated.Equal(feed.Updated) ||
		first.Summary != "A bright day & night." || first.Content.Type != "html" || feed.Entries[19].ID != home+"post/day2/" {
		t.Fatalf("unexpected entries: %s", raw)
	}
	for _, want := range []string{`href="` + home + `post/day2/?a=1&amp;b=2"`, `href="` + story + `#top"`, `href="https://example.net/page"`, `src="` + home + `media/moon.jpg"`} {
		if !strings.Contains(first.Content.HTML, want) {
			t.Errorf("missing %s in %s", want, first.Content.HTML)
		}
	}
	for _, page := range []string{"index.html", "404.html", "post/story/index.html", "tag/sky/index.html"} {
		head, _, _ := strings.Cut(readFile(t, filepath.Join(out, page)), "</head>")
		if !strings.Contains(head, `<link rel="alternate" type="application/atom+xml" title="Day &amp; night" href="/blog/feed.xml">`) {
			t.Errorf("missing feed link on %s", page)
		}
	}
	rec := httptest.NewRecorder()
	s.routes().ServeHTTP(rec, httptest.NewRequest("GET", "/feed.xml", nil))
	if rec.Code != 200 || rec.Header().Get("Content-Type") != "application/atom+xml; charset=utf-8" || rec.Body.String() != raw {
		t.Fatalf("unexpected feed response: %v", rec)
	}
}

func TestAtomFeedDatesAndCleanup(t *testing.T) {
	dir, out := t.TempDir(), t.TempDir()
	s := testSite(t, dir)
	s.origin, s.title = "https://example.org", "Writing"
	body, err := s.feed()
	if err != nil || !strings.Contains(string(body), "<updated>1970-01-01T00:00:00Z</updated>") {
		t.Fatalf("empty feed: %s, %v", body, err)
	}
	postFile(t, dir, "open.md", "", "Open")
	s.reload()
	if _, err := s.Export(out); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(out, "feed.xml")
	var feed atomFeed
	if err := xml.Unmarshal([]byte(readFile(t, path)), &feed); err != nil {
		t.Fatal(err)
	}
	p, ok := s.store.Get("open")
	if !ok || feed.Author != s.title || len(feed.Entries) != 1 || !feed.Entries[0].Updated.Equal(p.Date) || !feed.Updated.Equal(p.Date) {
		t.Fatalf("unexpected feed: %+v", feed)
	}
	s.origin = ""
	if _, err := s.Export(out); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) || strings.Contains(readFile(t, filepath.Join(out, "index.html")), "feed.xml") {
		t.Fatal("stale feed or link")
	}
	rec := httptest.NewRecorder()
	s.routes().ServeHTTP(rec, httptest.NewRequest("GET", "/feed.xml", nil))
	if rec.Code != 404 {
		t.Errorf("got %d without a url", rec.Code)
	}
	write(t, out, "feed.xml", "mine")
	if _, err := s.Export(out); err != nil || readFile(t, path) != "mine" {
		t.Fatalf("build did not preserve a private file: %v", err)
	}
}

func TestAtomFeedMedia(t *testing.T) {
	dir := t.TempDir()
	const pictures = `<img src="/media/a.jpg" srcset="/media/a.jpg 1x, /media/b.jpg 2x">

<video poster="/media/p.jpg" src="/media/v.mp4"></video>

<img srcset="/media/a.jpg, /media/b.jpg 2x">

<img data-src="/media/c.jpg" srcset="data:image/png;base64,AAAA 240w, /media/c.jpg 480w">`
	write(t, dir, "story.md", "---\ndate: 2025-01-21\n---\n# Story\n\n# Sentence\n\nA day.\n\n# Long\n\n"+pictures+"\n")
	s := testSite(t, dir)
	s.origin, s.base = "https://example.org", "/blog"
	body, err := s.feed()
	if err != nil {
		t.Fatal(err)
	}
	var feed atomFeed
	if err := xml.Unmarshal(body, &feed); err != nil {
		t.Fatal(err)
	}
	for _, line := range strings.Split(pictures, "\n\n") {
		want := strings.ReplaceAll(line, "/media/", "https://example.org/blog/media/")
		if !strings.Contains(feed.Entries[0].Content.HTML, want) {
			t.Errorf("missing %s in %s", want, feed.Entries[0].Content.HTML)
		}
	}
	page := string(withLinks([]byte(pictures), s.base, false))
	if want := strings.ReplaceAll(pictures, "/media/", "/blog/media/"); page != want {
		t.Errorf("built page got %s, want %s", page, want)
	}
	if page := string(withLinks([]byte(pictures), "", true)); page != pictures {
		t.Errorf("built page without a base got %s, want %s", page, pictures)
	}
}

func TestAtomFeedMediaURLs(t *testing.T) {
	dir, out := t.TempDir(), t.TempDir()
	write(t, dir, "story.md", `---
date: 2025-01-21
---
# Story

# Sentence

A day.

# Long

<video poster="/	/cdn.test/slash.jpg"></video>

<img src="/\cdn.test/first.jpg">

<img src="/\cdn.test\a.jpg">

<img src="\\cdn.test/b.jpg">

<img src="/\\cdn.test/c.jpg">

<img src="\/cdn.test/d.jpg">

<img src="data:text/plain,a\b">

<a href="mailto:a\b@x.test">m</a>

<a href="https:\\cdn.test\z">z</a>

<img src="local.jpg?x=\one#\two">

<video poster="/	\cdn.test/x.jpg"></video>

<a href="/&#13;&#10;\cdn.test/story">Story</a>

<img src="/media/100%.jpg" srcset="/media/100%25.jpg 1x, /media/100%%20large.jpg 2x">
`)
	s := testSite(t, dir)
	s.origin, s.base = "https://site.test", "/blog"
	rec := httptest.NewRecorder()
	s.routes().ServeHTTP(rec, httptest.NewRequest("GET", "/feed.xml", nil))
	if _, err := s.Export(out); err != nil {
		t.Fatal(err)
	}
	for source, body := range map[string]string{
		"served":   rec.Body.String(),
		"exported": readFile(t, filepath.Join(out, "feed.xml")),
	} {
		var feed atomFeed
		if err := xml.Unmarshal([]byte(body), &feed); err != nil {
			t.Fatalf("%s feed: %v", source, err)
		}
		if len(feed.Entries) != 1 {
			t.Fatalf("%s feed has %d entries", source, len(feed.Entries))
		}
		for _, want := range []string{
			`poster="https://cdn.test/slash.jpg"`,
			`src="https://cdn.test/first.jpg"`,
			`src="https://cdn.test/a.jpg"`,
			`src="https://cdn.test/b.jpg"`,
			`src="https://cdn.test/c.jpg"`,
			`src="https://cdn.test/d.jpg"`,
			`src="data:text/plain,a\b"`,
			`href="mailto:a\b@x.test"`,
			`href="https://cdn.test/z"`,
			`poster="https://cdn.test/x.jpg"`,
			`href="https://cdn.test/story"`,
			`src="https://site.test/blog/post/local.jpg?x=\one#%5Ctwo"`,
			`src="https://site.test/blog/media/100%25.jpg"`,
			`srcset="https://site.test/blog/media/100%25.jpg 1x, https://site.test/blog/media/100%25%20large.jpg 2x"`,
		} {
			if got := feed.Entries[0].Content.HTML; !strings.Contains(got, want) {
				t.Errorf("%s feed missing %s in %s", source, want, got)
			}
		}
	}
}

func TestAtomFeedQueryLooksLikeEntity(t *testing.T) {
	dir := t.TempDir()
	const links = `<a href="/search?a=1&copy=2">go</a> <a href="/search?a=1&amp;copy=2">go</a> <a href="/s?x=1&amp;y">go</a>`
	write(t, dir, "story.md", "---\ndate: 2025-01-21\n---\n# Story\n\n# Sentence\n\nA day.\n\n# Long\n\n"+links+"\n")
	s := testSite(t, dir)
	s.origin, s.base = "https://example.org", "/blog"
	body, err := s.feed()
	if err != nil {
		t.Fatal(err)
	}
	var feed atomFeed
	if err := xml.Unmarshal(body, &feed); err != nil {
		t.Fatal(err)
	}
	got := feed.Entries[0].Content.HTML
	for _, want := range []string{
		`href="https://example.org/blog/search?a=1&amp;copy=2">go</a> <a href="https://example.org/blog/search?a=1&amp;copy=2"`,
		`href="https://example.org/blog/s?x=1&amp;y"`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %s in %s", want, got)
		}
	}
	if strings.Contains(got, "©") {
		t.Errorf("decoded a reference in %s", got)
	}
}

func TestAtomFeedAttributeReferences(t *testing.T) {
	for _, tc := range []struct{ raw, escaped string }{
		{"&copy=2", "&amp;copy=2"},
		{"&copy2", "&amp;copy2"},
		{"&notit;", "&amp;notit;"},
		{"&notify;", "&amp;notify;"},
		{"&copyright;", "&amp;copyright;"},
		{"&amp;", "&amp;"},
		{"&amp", "&amp;"},
		{"&#35part", "#part"},
		{"&#x2F;", "/"},
		{"&eacute;", "é"},
		{"&copy", "©"},
		{"&notin;", "∉"},
	} {
		t.Run(tc.raw, func(t *testing.T) {
			dir := t.TempDir()
			link := `<a href="/s?q=` + tc.raw + `">n</a>`
			write(t, dir, "story.md", "---\ndate: 2025-01-21\n---\n# Story\n\n# Sentence\n\nA day.\n\n# Long\n\n"+link+"\n")
			s := testSite(t, dir)
			s.origin, s.base = "https://site.test", "/blog"
			body, err := s.feed()
			if err != nil {
				t.Fatal(err)
			}
			var feed atomFeed
			if err := xml.Unmarshal(body, &feed); err != nil {
				t.Fatal(err)
			}
			got := feed.Entries[0].Content.HTML
			want := `href="https://site.test/blog/s?q=` + tc.escaped + `"`
			if !strings.Contains(got, want) || strings.Contains(got, "¬") {
				t.Errorf("want %s in %s", want, got)
			}
		})
	}
}
