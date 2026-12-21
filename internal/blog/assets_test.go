package blog

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/wusher/baumkuchen/internal/content"
)

func assetSite(t *testing.T, static fstest.MapFS, base string) *Site {
	t.Helper()
	tpl := os.DirFS("../..")
	posts := t.TempDir()
	write(t, posts, "one.md", "---\ndate: 2026-01-01\ntags: [a]\n---\n\n# One\n\n# Sentence\n\n![p](/media/pic.png)\n")
	write(t, posts, "pic.png", "png")
	st := fstest.MapFS{}
	for k, v := range static {
		st[k] = v
	}
	site, err := New(Config{Content: content.NewDir(posts), Templates: tpl, Static: st, Base: base})
	if err != nil {
		t.Fatal(err)
	}
	return site
}

func baseStatic() fstest.MapFS {
	return fstest.MapFS{
		"static/style.css":            {Data: []byte("@font-face{src:url(fonts/jost.woff2)} a{src:url(\"fonts/literata.woff2\")} b{src:url(fonts/none.woff2)}")},
		"static/app.js":               {Data: []byte("//js")},
		"static/fonts/jost.woff2":     {Data: []byte("jost")},
		"static/fonts/literata.woff2": {Data: []byte("lit")},
	}
}

func indexOf(t *testing.T, s *Site) string {
	t.Helper()
	var b bytes.Buffer
	if err := s.renderTo(&b, "index.html", pageData{}); err != nil {
		t.Fatal(err)
	}
	return b.String()
}

var staticRef = regexp.MustCompile(`(?:href|src)="([^"]*/static/[^"]*)"`)

func TestEveryStaticAddressHasAHash(t *testing.T) {
	for _, base := range []string{"", "/baumkuchen"} {
		site := assetSite(t, baseStatic(), base)
		out := t.TempDir()
		if _, err := site.Export(out); err != nil {
			t.Fatal(err)
		}
		n := 0
		err := filepath.Walk(out, func(p string, info os.FileInfo, err error) error {
			if err != nil || info.IsDir() || !strings.HasSuffix(p, ".html") {
				return err
			}
			b, _ := os.ReadFile(p)
			for _, m := range staticRef.FindAllStringSubmatch(string(b), -1) {
				n++
				if !regexp.MustCompile(`\?v=[0-9a-f]{8}$`).MatchString(m[1]) {
					t.Errorf("%s: %s has no hash", p, m[1])
				}
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		if n < 4*3 {
			t.Errorf("base %q: only %d static addresses found", base, n)
		}
		css := readFile(t, filepath.Join(out, "static", "style.css"))
		for _, f := range []string{"jost", "literata"} {
			want := "fonts/" + f + ".woff2?v=" + assetHash([]byte(map[string]string{"jost": "jost", "literata": "lit"}[f]))
			if !strings.Contains(css, want) {
				t.Errorf("css lacks %s: %s", want, css)
			}
		}
		if !strings.Contains(css, "url(fonts/none.woff2)") {
			t.Error("a url to no file must stay")
		}
		idx := readFile(t, filepath.Join(out, "index.html"))
		if !strings.Contains(idx, `/static/fonts/jost.woff2?v=`+assetHash([]byte("jost"))) {
			t.Error("preload hash differs from the font hash")
		}
	}
}

func TestMediaHasNoHash(t *testing.T) {
	site := assetSite(t, baseStatic(), "")
	w := httptest.NewRecorder()
	site.routes().ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/post/one", nil))
	out := t.TempDir()
	if _, err := site.Export(out); err != nil {
		t.Fatal(err)
	}
	pages := map[string]string{
		"rendered post":     w.Body.String(),
		"exported post/one": readFile(t, filepath.Join(out, "post", "one", "index.html")),
	}
	mediaSrc := regexp.MustCompile(`src="(/media/[^"]*)"`)
	for name, body := range pages {
		if !strings.Contains(body, `src="/media/pic.png"`) {
			t.Errorf("%s lacks src=\"/media/pic.png\"", name)
		}
		for _, m := range mediaSrc.FindAllStringSubmatch(body, -1) {
			if strings.Contains(m[1], "?v=") {
				t.Errorf("%s: media carries a query: %s", name, m[1])
			}
		}
	}
}

func TestStaticAddressChangesWithContent(t *testing.T) {
	a := indexOf(t, assetSite(t, baseStatic(), ""))
	css := baseStatic()
	css["static/style.css"] = &fstest.MapFile{Data: append(baseStatic()["static/style.css"].Data, ' ')}
	b := indexOf(t, assetSite(t, css, ""))
	get := func(s, name string) string {
		return regexp.MustCompile(`/static/` + regexp.QuoteMeta(name) + `\?v=[0-9a-f]{8}`).FindString(s)
	}
	if get(a, "style.css") == get(b, "style.css") {
		t.Error("stylesheet address did not change")
	}
	if get(a, "app.js") != get(b, "app.js") {
		t.Error("script address changed")
	}
	font := baseStatic()
	font["static/fonts/jost.woff2"] = &fstest.MapFile{Data: []byte("jost2")}
	c := indexOf(t, assetSite(t, font, ""))
	if get(a, "fonts/jost.woff2") == get(c, "fonts/jost.woff2") || get(a, "style.css") == get(c, "style.css") {
		t.Error("font change must change font and stylesheet addresses")
	}
	if get(a, "fonts/literata.woff2") != get(c, "fonts/literata.woff2") {
		t.Error("other font changed")
	}
}

func TestExportIsByteIdentical(t *testing.T) {
	var dirs [2]string
	for i := range dirs {
		dirs[i] = t.TempDir()
		if _, err := assetSite(t, baseStatic(), "").Export(dirs[i]); err != nil {
			t.Fatal(err)
		}
	}
	var lists [2][]string
	for i, d := range dirs {
		err := filepath.Walk(d, func(p string, info os.FileInfo, err error) error {
			if err != nil || info.IsDir() {
				return err
			}
			rel, _ := filepath.Rel(d, p)
			lists[i] = append(lists[i], rel)
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		sort.Strings(lists[i])
	}
	if !slices.Equal(lists[0], lists[1]) {
		t.Fatalf("file lists differ:\n%v\n%v", lists[0], lists[1])
	}
	if !slices.Contains(lists[0], ".baumkuchen-build") {
		t.Error("manifest .baumkuchen-build not written")
	}
	for _, rel := range lists[0] {
		x, err := os.ReadFile(filepath.Join(dirs[0], rel))
		if err != nil {
			t.Fatal(err)
		}
		y, err := os.ReadFile(filepath.Join(dirs[1], rel))
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(x, y) {
			t.Errorf("%s differs between builds", rel)
		}
	}
}

func TestUnknownStaticNameFailsRender(t *testing.T) {
	site := assetSite(t, baseStatic(), "")
	site.templatesMu.Lock()
	site.assets.hashes = map[string]string{}
	site.templatesMu.Unlock()
	var b bytes.Buffer
	if err := site.renderTo(&b, "index.html", pageData{}); err == nil {
		t.Error("a missing static file must fail the render")
	}
}

func TestServeStaticWithHash(t *testing.T) {
	site := assetSite(t, baseStatic(), "")
	idx := indexOf(t, site)
	for _, m := range staticRef.FindAllStringSubmatch(idx, -1) {
		w := httptest.NewRecorder()
		site.routes().ServeHTTP(w, httptest.NewRequest(http.MethodGet, m[1], nil))
		if w.Code != 200 {
			t.Errorf("%s: %d", m[1], w.Code)
		}
		if strings.HasPrefix(m[1], "/static/style.css") && !strings.Contains(w.Body.String(), "jost.woff2?v=") {
			t.Error("stylesheet is not the rewritten one")
		}
	}
	w := httptest.NewRecorder()
	site.routes().ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/static/fonts/", nil))
	if w.Code != 404 {
		t.Errorf("folder: %d", w.Code)
	}
}

func TestDevStylesheetHashFollowsDisk(t *testing.T) {
	root := templatesOnDisk(t)
	posts := t.TempDir()
	postFile(t, posts, "one.md", "---\ndate: 2026-01-01\n---\n", "One")
	files := os.DirFS(root)
	site, err := New(Config{Content: content.NewDir(posts), Templates: files, Static: files, DevFiles: true})
	if err != nil {
		t.Fatal(err)
	}
	before := indexOf(t, site)
	write(t, filepath.Join(root, "static"), "style.css", "body { color: blue; }")
	after := indexOf(t, site)
	if before == after {
		t.Error("stylesheet address did not change")
	}
	w := httptest.NewRecorder()
	site.routes().ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/static/style.css", nil))
	if !strings.Contains(w.Body.String(), "blue") {
		t.Error("new css not served")
	}
}
