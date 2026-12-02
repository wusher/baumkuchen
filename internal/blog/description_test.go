package blog

import (
	"github.com/wusher/baumkuchen/internal/content"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func descriptionOf(t *testing.T, s *Site, path string) string {
	t.Helper()
	rec := httptest.NewRecorder()
	s.routes().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("%s: status %d", path, rec.Code)
	}
	body := rec.Body.String()
	const mark = `<meta name="description" content="`
	i := strings.Index(body, mark)
	if i < 0 {
		t.Fatalf("%s: no description in the page", path)
	}
	rest := body[i+len(mark):]
	return rest[:strings.Index(rest, `">`)]
}

func descSite(t *testing.T, description string) *Site {
	t.Helper()
	dir := t.TempDir()
	write(t, dir, "one.md", "# One\n\n# Sentence\n\nA *plain* line & more.\n\n# Paragraph\n\nOther text.\n")
	write(t, dir, "two.md", "# Two\n\n# Paragraph\n\nFirst here. Second here.\n")
	root := os.DirFS("../..")
	s, err := New(Config{Content: content.NewDir(dir), Templates: root, Static: root, Description: description})
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestIndexDescriptionDefault(t *testing.T) {
	got := descriptionOf(t, descSite(t, ""), "/")
	if got != DefaultDescription {
		t.Fatalf("got %q", got)
	}
	for _, old := range []string{"one sentence", "three pages"} {
		if strings.Contains(got, old) {
			t.Fatalf("old depth name %q in %q", old, got)
		}
	}
	for _, name := range []string{"Sentence", "Paragraph", "Short", "Medium", "Long"} {
		if !strings.Contains(got, name) {
			t.Fatalf("default lacks %s: %q", name, got)
		}
	}
}

func TestIndexDescriptionFromSettings(t *testing.T) {
	if got := descriptionOf(t, descSite(t, "My own words"), "/"); got != "My own words" {
		t.Fatalf("got %q", got)
	}
}

func TestPostDescriptionIsSentence(t *testing.T) {
	s := descSite(t, "My own words")
	if got := descriptionOf(t, s, "/post/one"); got != "A plain line &amp; more." {
		t.Fatalf("got %q", got)
	}
}

func TestPostDescriptionFirstSentenceOfShortest(t *testing.T) {
	s := descSite(t, "")
	if got := descriptionOf(t, s, "/post/two"); got != "First here." {
		t.Fatalf("got %q", got)
	}
}

func TestDescriptionSettingLoads(t *testing.T) {
	f, err := Load([]byte("description: Hello\n"))
	if err != nil || f.Description != "Hello" {
		t.Fatalf("got %q, %v", f.Description, err)
	}
	if Defaults().Description != DefaultDescription {
		t.Fatal("default not set")
	}
}
