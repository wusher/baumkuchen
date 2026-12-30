package blog

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/wusher/baumkuchen/internal/content"
)

func TestWebmanifest(t *testing.T) {
	for _, withIcons := range []bool{false, true} {
		posts := t.TempDir()
		postFile(t, posts, "open.md", "---\ndate: 2026-01-02\ntag: earth\n---\n", "Open")
		root := os.DirFS("../..")
		cfg := Config{Content: content.NewDir(posts), Templates: root, Static: root, Title: "A & B"}
		var picture string
		if withIcons {
			cfg.Base = "/blog"
			picture = readFile(t, pngFile(t, posts, "apple-touch-icon.png", 180, 180))
			write(t, posts, "favicon.svg", "<svg/>")
		}
		site, err := New(cfg)
		if err != nil {
			t.Fatal(err)
		}
		handler := site.routes()
		get := func(path string) *httptest.ResponseRecorder {
			w := httptest.NewRecorder()
			handler.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
			return w
		}
		out := t.TempDir()
		if _, err := site.Export(out); err != nil {
			t.Fatal(err)
		}
		checkLinks := func(page, base string) {
			t.Helper()
			if !strings.Contains(page, `<link rel="manifest" href="`+base+`/site.webmanifest">`) ||
				strings.Contains(page, `rel="apple-touch-icon"`) != withIcons ||
				(withIcons && !strings.Contains(page, `rel="apple-touch-icon" href="`+base+`/apple-touch-icon.png"`)) {
				t.Errorf("wrong home screen links for base %q with icons %t", base, withIcons)
			}
		}
		for route, file := range map[string]string{
			"/": "index.html", "/missing": "404.html", "/post/open": "post/open/index.html", "/tag/earth": "tag/earth/index.html",
		} {
			checkLinks(get(route).Body.String(), "")
			checkLinks(readFile(t, filepath.Join(out, file)), cfg.Base)
		}
		w := get("/site.webmanifest")
		if w.Code != 200 || w.Header().Get("Content-Type") != "application/manifest+json" {
			t.Fatalf("unexpected manifest response: %d %v", w.Code, w.Header())
		}
		checkManifest := func(body, base string) {
			t.Helper()
			var got map[string]any
			if err := json.Unmarshal([]byte(body), &got); err != nil {
				t.Fatal(err)
			}
			icons := []any{}
			if withIcons {
				icons = append(icons,
					map[string]any{"src": base + "/apple-touch-icon.png", "type": "image/png"},
					map[string]any{"src": base + "/favicon.svg", "type": "image/svg+xml"})
			}
			want := map[string]any{
				"name": cfg.Title, "short_name": cfg.Title, "start_url": base + "/", "scope": base + "/",
				"display": "browser", "background_color": "#fbfaf7", "theme_color": "#fbfaf7", "icons": icons,
			}
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("got %v, want %v", got, want)
			}
			if base == "" {
				paths := []string{got["start_url"].(string)}
				for _, icon := range got["icons"].([]any) {
					paths = append(paths, icon.(map[string]any)["src"].(string))
				}
				for _, path := range paths {
					if code := get(path).Code; code != 200 {
						t.Errorf("GET %s returned %d", path, code)
					}
				}
			}
		}
		checkManifest(w.Body.String(), "")
		checkManifest(readFile(t, filepath.Join(out, "site.webmanifest")), cfg.Base)
		if withIcons {
			w := get("/apple-touch-icon.png")
			if w.Code != 200 || w.Header().Get("Content-Type") != "image/png" || w.Body.String() != picture ||
				readFile(t, filepath.Join(out, "apple-touch-icon.png")) != picture {
				t.Error("expected the original touch icon from the server and build")
			}
		}
		if err := CleanBuild(out); err != nil {
			t.Fatal(err)
		}
		for _, file := range []string{"site.webmanifest", "apple-touch-icon.png"} {
			if _, err := os.Stat(filepath.Join(out, file)); !os.IsNotExist(err) {
				t.Errorf("%s after clean: %v", file, err)
			}
		}
	}
}

func TestWebmanifestBadTouchIcon(t *testing.T) {
	for _, size := range [][2]int{{0, 0}, {179, 179}, {180, 181}} {
		dir := t.TempDir()
		if size[0] == 0 {
			write(t, dir, "apple-touch-icon.png", "<svg/>")
		} else {
			pngFile(t, dir, "apple-touch-icon.png", size[0], size[1])
		}
		root := os.DirFS("../..")
		_, err := New(Config{Content: content.NewDir(dir), Templates: root, Static: root})
		if err == nil || !strings.Contains(err.Error(), "apple-touch-icon.png") {
			t.Errorf("expected an error naming the icon for %v, got %v", size, err)
		}
	}
}
