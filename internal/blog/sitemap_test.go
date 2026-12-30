package blog

import (
	"encoding/xml"
	"log"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func TestSitemapPages(t *testing.T) {
	dir := t.TempDir()
	postFile(t, dir, "about.md", "---\npinned: true\ndate: 2023-01-02\ntag: sky\n---\n", "About")
	postFile(t, dir, "open.md", "---\ndate: 2026-02-03\ntag: earth\n---\n", "Open")
	postFile(t, dir, "missing.md", "---\ntag: earth\n---\n", "Missing")
	postFile(t, dir, "broken.md", "---\ndate: wrong\ntag: a/b\n---\n", "Broken")
	postFile(t, dir, "hidden.md", "---\ndraft: true\ntag: secret\n---\n", "Hidden")
	site := testSite(t, dir)
	site.origin, site.base = "https://example.org", "/baumkuchen"
	for _, links := range []string{LinksBare, LinksSlash} {
		site.links = links
		var public string
		for _, drafts := range []bool{false, true} {
			out := t.TempDir()
			if _, err := site.ExportWith(out, drafts); err != nil {
				t.Fatal(err)
			}
			raw := readFile(t, filepath.Join(out, "sitemap.xml"))
			if drafts && raw != public {
				t.Fatal("including drafts changed the sitemap")
			}
			public = raw
			var set struct {
				XMLName xml.Name
				URLs    []struct {
					Loc     string  `xml:"loc"`
					LastMod *string `xml:"lastmod"`
				} `xml:"url"`
			}
			if err := xml.Unmarshal([]byte(raw), &set); err != nil {
				t.Fatal(err)
			}
			if set.XMLName.Local != "urlset" || set.XMLName.Space != "http://www.sitemaps.org/schemas/sitemap/0.9" || strings.Contains(raw, "priority") || strings.Contains(raw, "changefreq") {
				t.Fatalf("unexpected sitemap: %s", raw)
			}
			paths := []string{"/"}
			for _, p := range site.store.Published() {
				paths = append(paths, PostPath(p.Slug))
			}
			paths = append(paths, "/tag/sky", "/tag/earth")
			if len(set.URLs) != 7 || len(set.URLs) != len(paths) {
				t.Fatalf("unexpected pages: %s", raw)
			}
			dates := map[string]string{"/post/about": "2023-01-02", "/post/open": "2026-02-03"}
			for i, path := range paths {
				u := set.URLs[i]
				if want := site.AbsoluteURL(path); u.Loc != want {
					t.Errorf("got %q, want %q", u.Loc, want)
				}
				checkCanonical(t, readFile(t, filepath.Join(out, path, "index.html")), u.Loc)
				want, dated := dates[path]
				if (u.LastMod != nil) != dated || dated && *u.LastMod != want {
					t.Errorf("wrong lastmod for %s in %s", path, raw)
				}
			}
		}
	}
}

func TestSitemapDisabled(t *testing.T) {
	for _, block := range []bool{false, true} {
		site, _ := siteWithPosts(t)
		if block {
			site.origin, site.blockRobots = "https://example.org", true
		}
		var info strings.Builder
		site.info = log.New(&info, "", 0)
		out := t.TempDir()
		if _, err := site.Export(out); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(filepath.Join(out, "sitemap.xml")); !os.IsNotExist(err) {
			t.Errorf("expected no sitemap, got %v", err)
		}
		if !block && strings.Count(info.String(), "sitemap.xml") != 1 {
			t.Errorf("expected one sitemap notice, got %q", info.String())
		}
		if strings.Contains(readFile(t, filepath.Join(out, "robots.txt")), "Sitemap:") {
			t.Error("robots.txt names a missing sitemap")
		}
	}
}

func TestSitemapLimit(t *testing.T) {
	site := testSite(t, t.TempDir())
	site.origin = "https://example.org"
	for i := 0; i < 49999; i++ {
		site.store.posts = append(site.store.posts, &Post{Slug: strconv.Itoa(i)})
	}
	if body, err := site.sitemap(); err != nil || strings.Count(string(body), "<loc>") != 50000 {
		t.Fatalf("expected 50000 addresses, error %v", err)
	}
	site.store.posts[0].Tag = "extra"
	if _, err := site.Export(t.TempDir()); err == nil || !strings.Contains(err.Error(), "50000") {
		t.Fatalf("expected sitemap limit error, got %v", err)
	}
}

func TestSitemapIndexOnly(t *testing.T) {
	site := testSite(t, t.TempDir())
	site.origin = "https://example.org"
	body, err := site.sitemap()
	if err != nil || !strings.Contains(string(body), "<loc>https://example.org/</loc>") {
		t.Fatalf("expected the index, got %s, %v", body, err)
	}
}
