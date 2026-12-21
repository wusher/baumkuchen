package blog

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func tagGet(site *Site, path string) (int, string) {
	rec := httptest.NewRecorder()
	site.routes().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
	return rec.Code, rec.Body.String()
}

func tagSite(t *testing.T) *Site {
	t.Helper()
	dir := t.TempDir()
	postFile(t, dir, "a.md", "---\ndate: 2026-01-03\ntag: earth\n---\n", "Alpha")
	postFile(t, dir, "b.md", "---\ndate: 2026-01-02\ntag: Earth\n---\n", "Bravo")
	postFile(t, dir, "c.md", "---\ndate: 2026-01-01\ntag: sky\n---\n", "Charlie")
	postFile(t, dir, "d.md", "---\ndate: 2026-01-04\ntag: earth\ndraft: true\n---\n", "Delta")
	postFile(t, dir, "e.md", "---\ndate: 2025-01-01\ntag: earth\npinned: true\n---\n", "Echo")
	postFile(t, dir, "f.md", "---\ndate: 2026-01-05\n---\n", "Foxtrot")
	postFile(t, dir, "g.md", "---\ndate: 2026-01-06\ntag: my tag\n---\n", "Golf")
	postFile(t, dir, "h.md", "---\ndate: 2026-01-07\ntag: café ☕\n---\n", "Hotel")
	postFile(t, dir, "i.md", "---\ndate: 2026-01-08\ntag: only-draft\ndraft: true\n---\n", "India")
	return testSite(t, dir)
}

func TestTagPage_FilteringExactAndCaseSensitive(t *testing.T) {
	site := tagSite(t)
	code, body := tagGet(site, "/tag/earth")
	if code != http.StatusOK {
		t.Fatalf("status = %d", code)
	}
	for _, want := range []string{"Alpha", "Echo", "Delta"} {
		if !strings.Contains(body, want) {
			t.Errorf("missing %s", want)
		}
	}
	for _, gone := range []string{"Bravo", "Charlie", "Foxtrot", "Golf", "Hotel"} {
		if strings.Contains(body, gone) {
			t.Errorf("unexpected %s", gone)
		}
	}
	_, upper := tagGet(site, "/tag/Earth")
	if !strings.Contains(upper, "Bravo") || strings.Contains(upper, "Alpha") {
		t.Error("tag match is not case sensitive")
	}
	if code, _ := tagGet(site, "/tag/eart"); code != http.StatusNotFound {
		t.Errorf("prefix matched: %d", code)
	}
}

func TestTagPage_HeadingTitleAndPinned(t *testing.T) {
	site := tagSite(t)
	site.heading = "Site Heading"
	site.title = "My Site"
	_, body := tagGet(site, "/tag/earth")
	if !strings.Contains(body, "<h1>earth</h1>") || strings.Contains(body, "Site Heading") {
		t.Error("tag heading should replace the site heading")
	}
	if !strings.Contains(body, "<title>earth · My Site</title>") {
		t.Errorf("title wrong: %s", body[:strings.Index(body, "</title>")+8])
	}
	pin, sep, alpha := strings.Index(body, "Echo"), strings.Index(body, `<hr class="split">`), strings.Index(body, "Alpha")
	if pin < 0 || sep < 0 || alpha < 0 || !(pin < sep && sep < alpha) {
		t.Errorf("pinned not above separator: %d %d %d", pin, sep, alpha)
	}
	_, index := tagGet(site, "/")
	if !strings.Contains(index, "<h1>Site Heading</h1>") {
		t.Error("index lost its heading")
	}
}

func TestTagPage_UnknownAndEmpty404(t *testing.T) {
	site := tagSite(t)
	for _, p := range []string{"/tag/nope", "/tag/"} {
		if code, _ := tagGet(site, p); code != http.StatusNotFound {
			t.Errorf("%s = %d, want 404", p, code)
		}
	}
}

func TestTagPage_Drafts(t *testing.T) {
	site := tagSite(t)
	_, body := tagGet(site, "/tag/earth")
	if !strings.Contains(body, `<span class="draft">draft</span>`) {
		t.Error("draft not marked")
	}
	if code, _ := tagGet(site, "/tag/only-draft"); code != http.StatusOK {
		t.Errorf("draft-only tag = %d", code)
	}
	site.hideDrafts = true
	_, body = tagGet(site, "/tag/earth")
	if strings.Contains(body, "Delta") || strings.Contains(body, `class="draft"`) {
		t.Error("hidden draft shown")
	}
	if code, _ := tagGet(site, "/tag/only-draft"); code != http.StatusNotFound {
		t.Errorf("draft-only tag with HideDrafts = %d, want 404", code)
	}
}

func TestTagPage_EscapedSpacesAndNonASCII(t *testing.T) {
	site := tagSite(t)
	for tag, want := range map[string]string{"my tag": "Golf", "café ☕": "Hotel"} {
		path := TagPath(tag)
		if strings.Contains(path[len("/tag/"):], "/") {
			t.Errorf("%q escaped to more than one segment: %s", tag, path)
		}
		code, body := tagGet(site, path)
		if code != http.StatusOK || !strings.Contains(body, want) {
			t.Errorf("%s = %d, missing %s", path, code, want)
		}
	}
	if got := TagPath("a/b c"); got != "/tag/a%2Fb%20c" {
		t.Errorf("TagPath = %s", got)
	}
}

func TestTagPath_IsInTheFuncMap(t *testing.T) {
	site := tagSite(t)
	site.templatesMu.RLock()
	defer site.templatesMu.RUnlock()
	tpl := site.pages["index.html"]
	if _, err := tpl.New("probe").Parse(`{{tagPath "a b"}}`); err != nil {
		t.Fatal(err)
	}
}

func TestTagPage_TrailingSlashParity(t *testing.T) {
	site := tagSite(t)
	for _, tag := range []string{"earth", "sky", "my%20tag", "caf%C3%A9%20%E2%98%95"} {
		wantCode, want := tagGet(site, "/tag/"+tag)
		if wantCode != http.StatusOK {
			t.Fatalf("%s: base status %d", tag, wantCode)
		}
		code, body := tagGet(site, "/tag/"+tag+"/")
		if code != wantCode || body != want {
			t.Errorf("%s/: status %d, same page = %v", tag, code, body == want)
		}
	}
	if code, _ := tagGet(site, "/tag/nope/"); code != http.StatusNotFound {
		t.Errorf("unknown tag with slash: %d", code)
	}
}

func TestTagPage_TrailingSlashUnsafeStill404(t *testing.T) {
	site := tagSite(t)
	// Strict 404: an interior slash is never a tag.
	for _, path := range []string{"/tag/a/b", "/tag/a/b/", "/tag/", "/tag/a%2Fb/", "/tag/a%2Fb"} {
		if code, _ := tagGet(site, path); code != http.StatusNotFound {
			t.Errorf("%s: status %d, want 404", path, code)
		}
	}
	// A doubled slash is a 404 directly, never a redirect first. Go through a
	// real server with redirects off so the mux's own cleaning is in play.
	srv := httptest.NewServer(site.routes())
	defer srv.Close()
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}}
	for _, path := range []string{"/tag/a//", "/tag//", "/tag///", "/tag/a///"} {
		resp, err := client.Get(srv.URL + path)
		if err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusNotFound || resp.Header.Get("Location") != "" {
			t.Errorf("%s: status %d location %q, want direct 404", path, resp.StatusCode, resp.Header.Get("Location"))
		}
	}
	// Valid parity and other routing are untouched.
	if resp, err := client.Get(srv.URL + "/tag/earth/"); err != nil || resp.StatusCode != http.StatusOK {
		t.Errorf("/tag/earth/: %v %v", resp, err)
	}
	// The mux sends /tag to /tag/.
	resp, err := client.Get(srv.URL + "/tag")
	if err != nil {
		t.Fatalf("/tag: %v", err)
	}
	resp.Body.Close()
	if (resp.StatusCode != http.StatusMovedPermanently && resp.StatusCode != http.StatusTemporaryRedirect) ||
		resp.Header.Get("Location") != "/tag/" {
		t.Errorf("/tag: status %d location %q, want a redirect to /tag/", resp.StatusCode, resp.Header.Get("Location"))
	}
}

func TestTagPage_DotSegmentsAre404(t *testing.T) {
	site := tagSite(t)
	paths := []string{
		"/tag/..", "/tag/%2e%2e", "/tag/%2e%2e/", "/tag/%2E%2E", "/tag/../",
		"/tag/%2e/", "/tag/%2e", "/tag/./", "/post/%2e%2e", "/post/..", "/post/%2e%2e/",
	}
	for _, path := range paths {
		if code, _ := tagGet(site, path); code != http.StatusNotFound {
			t.Errorf("handler %s: status %d, want 404", path, code)
		}
	}
	// Through a real server with redirects off: a direct 404, no redirect to /.
	srv := httptest.NewServer(site.routes())
	defer srv.Close()
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}}
	for _, path := range paths {
		resp, err := client.Get(srv.URL + path)
		if err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusNotFound || resp.Header.Get("Location") != "" {
			t.Errorf("server %s: status %d location %q, want direct 404", path, resp.StatusCode, resp.Header.Get("Location"))
		}
	}
	for _, path := range []string{"/tag/earth", "/tag/earth/", "/tag/my%20tag"} {
		if code, _ := tagGet(site, path); code != http.StatusOK {
			t.Errorf("%s: status %d, want 200", path, code)
		}
	}
}
