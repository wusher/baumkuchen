package blog

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/wusher/baumkuchen/internal/content"
)

func linkSite(t *testing.T) *Site {
	t.Helper()
	dir := t.TempDir()
	postFile(t, dir, "a.md", "---\ndate: 2026-01-03\ntag: earth\n---\n", "Alpha")
	postFile(t, dir, "b.md", "---\ndate: 2026-01-02\ntag: my tag\n---\n", "Bravo")
	postFile(t, dir, "c.md", "---\ndate: 2026-01-01\n---\n", "Charlie")
	return testSite(t, dir)
}

// The tag on a home card and on a post is a link to the page of that tag,
// written with tagPath so a space or a slash stays one segment.
func TestTagLinksOnHomeCardsAndPosts(t *testing.T) {
	// arrange
	site := linkSite(t)
	rec := httptest.NewRecorder()
	site.routes().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, PostPath("a"), nil))
	post := rec.Body.String()
	rec = httptest.NewRecorder()
	site.routes().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, PostPath("b"), nil))
	spaced := rec.Body.String()

	// act
	index := servedIndex(site)

	// assert
	for name, c := range map[string]struct{ page, want string }{
		"home":        {index, `<a class="tag" href="/tag/earth">earth</a>`},
		"home spaced": {index, `<a class="tag" href="/tag/my%20tag">my tag</a>`},
		"post":        {post, `<a class="tag" href="/tag/earth">earth</a>`},
		"post spaced": {spaced, `<a class="tag" href="/tag/my%20tag">my tag</a>`},
	} {
		if !strings.Contains(c.page, c.want) {
			t.Errorf("%s: missing %s", name, c.want)
		}
		if strings.Contains(c.page, `<span class="tag">`) {
			t.Errorf("%s: the tag is still a span", name)
		}
	}
	if n := strings.Count(index, `class="tag"`); n != 2 {
		t.Errorf("home has %d tag links, want 2 (the untagged post has none)", n)
	}
}

// A card on a tag page may link to the page it is on.
func TestTagPageCardsLinkTheSamePage(t *testing.T) {
	// act
	_, body := tagGet(linkSite(t), "/tag/earth")

	// assert
	if !strings.Contains(body, `<a class="tag" href="/tag/earth">earth</a>`) {
		t.Errorf("tag page card lacks its tag link:\n%s", body)
	}
}

// A built site under a folder keeps the tag link inside the folder.
func TestExportTagLinksUnderABase(t *testing.T) {
	// arrange
	dir := t.TempDir()
	postFile(t, dir, "one.md", "---\ndate: 2026-01-01\ntag: a\n---\n", "One")
	root := os.DirFS("../..")
	site, err := New(Config{Content: content.NewDir(dir), Templates: root, Static: root, Base: "baumkuchen/"})
	if err != nil {
		t.Fatal(err)
	}
	out := t.TempDir()

	// act
	if _, err := site.Export(out); err != nil {
		t.Fatal(err)
	}
	index := readFile(t, filepath.Join(out, "index.html"))
	post := readFile(t, filepath.Join(out, "post", "one", "index.html"))

	// assert
	for name, page := range map[string]string{"index": index, "post": post} {
		if !strings.Contains(page, `href="/baumkuchen/tag/a"`) {
			t.Errorf("%s lacks href=\"/baumkuchen/tag/a\"", name)
		}
		if strings.Contains(page, `href="/tag/`) {
			t.Errorf("%s left a tag link at the root", name)
		}
	}
}
