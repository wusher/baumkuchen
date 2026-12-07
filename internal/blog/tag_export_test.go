package blog

import (
	"bytes"
	"log"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func tagPage(out, tag string) (string, bool) {
	b, err := os.ReadFile(filepath.Join(out, "tag", tag, "index.html"))
	return string(b), err == nil
}

func tagExportSite(t *testing.T, base string) (*Site, *bytes.Buffer) {
	t.Helper()
	dir := t.TempDir()
	postFile(t, dir, "a1.md", "---\ndate: 2026-01-03\ntag: a\n---\n", "Alpha")
	postFile(t, dir, "a2.md", "---\ndate: 2026-01-02\ntag: a\npinned: true\n---\n", "Apex")
	postFile(t, dir, "b.md", "---\ndate: 2026-01-01\ntag: b\n---\n", "Bravo")
	postFile(t, dir, "n.md", "---\ndate: 2026-01-01\n---\n", "Nada")
	postFile(t, dir, "d.md", "---\ndate: 2026-01-04\ntag: b\ndraft: true\n---\n", "Draftb")
	postFile(t, dir, "x.md", "---\ndate: 2026-01-04\ntag: only\ndraft: true\n---\n", "Draftonly")
	s := testSite(t, dir)
	var w bytes.Buffer
	s.warn = log.New(&w, "", 0)
	if base != "" {
		s.base = cleanBase(base)
	}
	return s, &w
}

func TestExportWritesOneTagPagePerDistinctTag(t *testing.T) {
	s, _ := tagExportSite(t, "")
	out := t.TempDir()
	if _, err := s.ExportWith(out, false); err != nil {
		t.Fatal(err)
	}
	a, ok := tagPage(out, "a")
	if !ok || !strings.Contains(a, "Alpha") || !strings.Contains(a, "Apex") || strings.Contains(a, "Bravo") {
		t.Errorf("tag a page wrong (exists=%v)", ok)
	}
	b, ok := tagPage(out, "b")
	if !ok || !strings.Contains(b, "Bravo") || strings.Contains(b, "Draftb") {
		t.Errorf("tag b page wrong (exists=%v)", ok)
	}
	if _, ok := tagPage(out, "only"); ok {
		t.Error("a draft-only tag has a page in the public build")
	}
	if _, err := os.Stat(filepath.Join(out, "tag", "index.html")); err == nil {
		t.Error("an empty tag got a page")
	}
	// same content as the server
	_, live := tagGet(s, "/tag/a")
	if live != a {
		t.Error("the exported page differs from the server's")
	}
}

func TestExportDraftsModeHasDraftTags(t *testing.T) {
	s, _ := tagExportSite(t, "")
	out := t.TempDir()
	if _, err := s.ExportWith(out, true); err != nil {
		t.Fatal(err)
	}
	if p, ok := tagPage(out, "only"); !ok || !strings.Contains(p, "Draftonly") {
		t.Error("draft-only tag page missing in drafts mode")
	}
	if p, _ := tagPage(out, "b"); !strings.Contains(p, "Draftb") {
		t.Error("tag b lacks its draft in drafts mode")
	}
}

func TestExportTagManifestCleanAndStale(t *testing.T) {
	s, _ := tagExportSite(t, "")
	out := t.TempDir()
	if _, err := s.ExportWith(out, true); err != nil {
		t.Fatal(err)
	}
	names, err := readManifest(out)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(strings.Join(names, " "), "tag/a/index.html") {
		t.Errorf("manifest lacks tag pages: %v", names)
	}
	// a public build removes the draft-only tag page and its folder
	if _, err := s.ExportWith(out, false); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(out, "tag", "only")); err == nil {
		t.Error("stale draft-only tag page stayed")
	}
	if _, ok := tagPage(out, "a"); !ok {
		t.Error("tag a page was removed")
	}
	if err := CleanBuild(out); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(out, "tag")); err == nil {
		t.Error("clean left the tag folder")
	}
}

func TestExportRefusesUnknownDraftOnlyTagPage(t *testing.T) {
	s, _ := tagExportSite(t, "")
	out := t.TempDir()
	if err := os.MkdirAll(filepath.Join(out, "tag", "only"), 0o755); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(out, "tag", "only"), "index.html", "mine")
	if _, err := s.ExportWith(out, false); err == nil {
		t.Error("expected a refusal")
	}
}

func TestExportTagPagesUseBase(t *testing.T) {
	s, _ := tagExportSite(t, "/blog")
	out := t.TempDir()
	if _, err := s.ExportWith(out, false); err != nil {
		t.Fatal(err)
	}
	p, _ := tagPage(out, "a")
	if !strings.Contains(p, `href="/blog/post/`) || strings.Contains(p, `href="/post/`) {
		t.Errorf("links not prefixed with the base:\n%s", p)
	}
}

func TestExportSkipsUnsafeTags(t *testing.T) {
	for _, tag := range []string{"../x", `a\b`, "a/b", ".", ".."} {
		dir := t.TempDir()
		postFile(t, dir, "u.md", "---\ndate: 2026-01-03\ntag: "+tag+"\n---\n", "Unsafe")
		postFile(t, dir, "g.md", "---\ndate: 2026-01-02\ntag: good\n---\n", "Good")
		s := testSite(t, dir)
		var w bytes.Buffer
		s.warn = log.New(&w, "", 0)
		parent := t.TempDir()
		out := filepath.Join(parent, "out")
		if _, err := s.ExportWith(out, false); err != nil {
			t.Fatalf("%q: %v", tag, err)
		}
		if !strings.Contains(w.String(), "no page") {
			t.Errorf("%q: no warning: %q", tag, w.String())
		}
		if _, ok := tagPage(out, "good"); !ok {
			t.Errorf("%q: good page missing", tag)
		}
		// nothing outside out/, and no stray tag page inside
		if ents, _ := os.ReadDir(parent); len(ents) != 1 {
			t.Errorf("%q: something escaped: %v", tag, ents)
		}
		ents, _ := os.ReadDir(filepath.Join(out, "tag"))
		if len(ents) != 1 {
			t.Errorf("%q: tag folder holds %d entries", tag, len(ents))
		}
		assertUnsafeTagNotServed(t, s, tag)
	}
}

// assertUnsafeTagNotServed: a non-dot unsafe tag must be a strict 404. A dot
// segment tag ("." / "..") is cleaned by the mux into a redirect (301 before
// Go 1.22, 307 since); that redirect must be to a normalized path, and following
// it must never serve a tag page (no 200).
func assertUnsafeTagNotServed(t *testing.T, s *Site, tag string) {
	t.Helper()
	path := TagPath(tag)
	code, _ := tagGet(s, path)
	if tag != "." && tag != ".." {
		if code != http.StatusNotFound {
			t.Errorf("%q: server status %d, want strict 404", tag, code)
		}
		return
	}
	switch code {
	case 301, 307, 308:
	default:
		t.Fatalf("%q: server status %d, want a redirect", tag, code)
	}
	rec := httptest.NewRecorder()
	s.routes().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
	t.Logf("%q: status %d Location %q", tag, code, rec.Header().Get("Location"))
	loc, err := url.Parse(rec.Header().Get("Location"))
	if err != nil || loc.Path == "" {
		t.Fatalf("%q: bad Location %q", tag, rec.Header().Get("Location"))
	}
	if loc.Path != "/" && loc.Path != "/tag/" {
		t.Errorf("%q: Location %q is not the normalized /tag/ or /", tag, loc.Path)
	}
	for _, seg := range strings.Split(loc.Path, "/") {
		if seg == "." || seg == ".." {
			t.Errorf("%q: Location %q still has a dot segment", tag, loc.Path)
		}
	}
	// follow the redirect: it must not serve a tag page for an unsafe tag
	fcode, fbody := tagGet(s, loc.RequestURI())
	if loc.Path == "/tag/" && fcode == 200 && strings.Contains(fbody, "Unsafe") {
		t.Errorf("%q: followed redirect served the unsafe post", tag)
	}
	if loc.Path == "/tag/" && fcode != 404 {
		t.Errorf("%q: followed /tag/ status %d, want 404", tag, fcode)
	}
}
