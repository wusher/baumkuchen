package blog

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/wusher/baumkuchen/internal/content"
)

func TestStructuredData(t *testing.T) {
	dir := t.TempDir()
	const title = "Read </script> & write"
	postFile(t, dir, "x.md", "---\ndate: 2026-01-02\ntag: t\n---\n", title)
	postFile(t, dir, "missing.md", "", "Missing")
	postFile(t, dir, "bad.md", "---\ndate: yesterday\n---\n", "Bad")
	postFile(t, dir, "page.md", "---\npinned: true\n---\n", "Page")
	root := os.DirFS("../..")
	const origin = "https://example.com"
	for _, cfg := range []struct{ name, url, author, lang string }{
		{"published", origin, "Ada Lee", "en"},
		{"anonymous", origin, "", "de-CH"},
		{"local", "", "Ada Lee", "en"},
	} {
		t.Run(cfg.name, func(t *testing.T) {
			site, err := New(Config{
				Content: content.NewDir(dir), Templates: root, Static: root,
				URL: cfg.url, Base: "/blog", Links: LinksSlash,
				Title: "Journal", Description: "Notes", Author: cfg.author, Lang: cfg.lang,
			})
			if err != nil {
				t.Fatal(err)
			}
			out := t.TempDir()
			if _, err := site.Export(out); err != nil {
				t.Fatal(err)
			}
			const base = origin + "/blog/"
			index := map[string]any{
				"@context": "https://schema.org", "@type": "WebSite",
				"name": "Journal", "description": "Notes", "url": base, "inLanguage": cfg.lang,
			}
			post := func(slug, headline string) map[string]any {
				address := base + "post/" + slug + "/"
				data := map[string]any{
					"@context": "https://schema.org", "@type": "BlogPosting",
					"headline": headline, "description": "A short line about it.",
					"url": address, "mainEntityOfPage": address, "inLanguage": cfg.lang,
				}
				if cfg.author != "" {
					data["author"] = map[string]any{"@type": "Person", "name": cfg.author}
				}
				return data
			}
			dated := post("x", title)
			dated["datePublished"] = "2026-01-02"

			for _, p := range []struct {
				path, file string
				want       map[string]any
			}{
				{"/", "index.html", index},
				{"/post/x", "post/x/index.html", dated},
				{"/post/missing", "post/missing/index.html", post("missing", "Missing")},
				{"/post/bad", "post/bad/index.html", post("bad", "Bad")},
				{"/post/page", "post/page/index.html", nil},
				{"/tag/t", "tag/t/index.html", nil},
				{"/missing", "404.html", nil},
			} {
				t.Run(p.path, func(t *testing.T) {
					status, served := tagGet(site, p.path)
					wantStatus := 200
					if p.file == "404.html" {
						wantStatus = 404
					}
					if status != wantStatus {
						t.Fatalf("got status %d, want %d", status, wantStatus)
					}
					built, err := os.ReadFile(filepath.Join(out, p.file))
					if err != nil {
						t.Fatal(err)
					}
					if cfg.url == "" {
						p.want = nil
					}
					t.Run("server", func(t *testing.T) { checkJSONLD(t, served, p.want) })
					t.Run("export", func(t *testing.T) { checkJSONLD(t, string(built), p.want) })
				})
			}
		})
	}
}

func checkJSONLD(t *testing.T, page string, want map[string]any) {
	t.Helper()
	if want == nil {
		if strings.Contains(page, "application/ld+json") {
			t.Error("unexpected JSON-LD")
		}
		return
	}
	checkCanonical(t, page, want["url"].(string))
	_, head, _ := strings.Cut(page, "<head>")
	head, _, closed := strings.Cut(head, "</head>")
	_, script, found := strings.Cut(head, `<script type="application/ld+json">`)
	raw, _, ended := strings.Cut(script, "</script>")
	if !closed || !found || !ended || strings.Count(page, "application/ld+json") != 1 {
		t.Fatalf("want one JSON-LD script in the head: %s", head)
	}
	if strings.ContainsAny(raw, "<>&") {
		t.Errorf("unescaped HTML in %s", raw)
	}
	var got map[string]any
	if err := json.Unmarshal([]byte(raw), &got); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}
