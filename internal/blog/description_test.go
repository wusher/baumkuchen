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
	write(t, dir, "two.md", "# Two\n\n# Paragraph\n\nThe first sentence is here. Second here.\n")
	root := os.DirFS("../..")
	s, err := New(Config{Content: content.NewDir(dir), Templates: root, Static: root, Description: description})
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// TestIndexDescriptionDefault checks that a site with no description of its own
// shows the built-in default on the index, naming the five current depths.
func TestIndexDescriptionDefault(t *testing.T) {
	// arrange: a site whose settings leave the description empty
	s := descSite(t, "")

	// act
	got := descriptionOf(t, s, "/")

	// assert
	if got != DefaultDescription {
		t.Fatalf("index description = %q, want the default %q", got, DefaultDescription)
	}
	for _, old := range []string{"one sentence", "three pages"} {
		if strings.Contains(got, old) {
			t.Fatalf("index description %q still holds the old depth name %q", got, old)
		}
	}
	for _, name := range []string{"Sentence", "Paragraph", "Short", "Medium", "Long"} {
		if !strings.Contains(got, name) {
			t.Fatalf("index description %q lacks the depth name %s", got, name)
		}
	}
}

// TestIndexDescriptionFromSettings checks that a description set in the
// settings replaces the default on the index.
func TestIndexDescriptionFromSettings(t *testing.T) {
	// arrange
	s := descSite(t, "My own words")

	// act
	got := descriptionOf(t, s, "/")

	// assert
	if got != "My own words" {
		t.Fatalf("index description = %q, want the configured %q", got, "My own words")
	}
}

// TestPostDescriptionIsSentence checks that a post with a Sentence depth uses
// it, as plain text, for its description.
func TestPostDescriptionIsSentence(t *testing.T) {
	// arrange
	s := descSite(t, "My own words")

	// act
	got := descriptionOf(t, s, "/post/one")

	// assert
	if want := "A plain line &amp; more."; got != want {
		t.Fatalf("post description = %q, want %q", got, want)
	}
}

// TestPostDescriptionFirstSentenceOfShortest checks that a post with no
// Sentence depth uses the first sentence of its shortest depth.
func TestPostDescriptionFirstSentenceOfShortest(t *testing.T) {
	// arrange
	s := descSite(t, "")

	// act
	got := descriptionOf(t, s, "/post/two")

	// assert
	if want := "The first sentence is here."; got != want {
		t.Fatalf("post description = %q, want %q", got, want)
	}
}

// TestDescriptionSettingLoads checks that the description setting is read from
// a settings file and that the defaults carry the built-in description.
func TestDescriptionSettingLoads(t *testing.T) {
	// arrange
	raw := []byte("description: Hello\n")

	// act
	f, err := Load(raw)
	def := Defaults().Description

	// assert
	if err != nil || f.Description != "Hello" {
		t.Fatalf("Load(%q) description = %q, err %v, want %q", raw, f.Description, err, "Hello")
	}
	if def != DefaultDescription {
		t.Fatalf("Defaults().Description = %q, want %q", def, DefaultDescription)
	}
}

// TestPostDescriptionKeepsAbbreviations is a regression test: a sentence that
// begins with a short title such as "Dr." must not be cut at that title, so
// the whole first sentence is the description.
func TestPostDescriptionKeepsAbbreviations(t *testing.T) {
	// arrange: a post whose only depth opens with "Dr." and "e.g."
	dir := t.TempDir()
	write(t, dir, "dr.md", "# Dr\n\n# Paragraph\n\nDr. Smith found e.g. three things. Then more.\n")
	root := os.DirFS("../..")
	s, err := New(Config{Content: content.NewDir(dir), Templates: root, Static: root})
	if err != nil {
		t.Fatal(err)
	}

	// act
	got := descriptionOf(t, s, "/post/dr")

	// assert
	if want := "Dr. Smith found e.g. three things."; got != want {
		t.Fatalf("post description = %q, want %q", got, want)
	}
}

// TestPostDescriptionSentenceDepthIsPlain is a regression test: a Sentence
// depth with a footnote and inline tags gives plain text, with the footnote
// reference and list removed and no space added where an inline tag was.
func TestPostDescriptionSentenceDepthIsPlain(t *testing.T) {
	// arrange: a Sentence depth with a footnote and bold text
	dir := t.TempDir()
	write(t, dir, "fn.md", "# Fn\n\n# Sentence\n\nWater is wet.[^1] It says \"so\" <b>twice</b>.\n\n[^1]: A note about water.\n")
	root := os.DirFS("../..")
	s, err := New(Config{Content: content.NewDir(dir), Templates: root, Static: root})
	if err != nil {
		t.Fatal(err)
	}

	// act
	got := descriptionOf(t, s, "/post/fn")

	// assert
	if want := "Water is wet. It says “so” twice."; got != want {
		t.Fatalf("post description = %q, want %q", got, want)
	}
}

// TestFirstSentence checks the first sentence is found past abbreviations and
// that short sentences are kept.
func TestFirstSentence(t *testing.T) {
	cases := []struct{ in, want string }{
		{"I met yesterday with Dr. Smith in the town. Then more.", "I met yesterday with Dr. Smith in the town."},
		{"Dr. Smith found e.g. three good things. Then more.", "Dr. Smith found e.g. three good things."},
		{"It works. The second sentence is here.", "It works."},
		{"First here. Second here.", "First here."},
		{"Version 2.0 is out now for all users. More.", "Version 2.0 is out now for all users."},
		{"J. R. Smith left the U.S. in approx. May. Then more.", "J. R. Smith left the U.S. in approx. May."},
		{"No stop here", "No stop here"},
	}
	for _, c := range cases {
		if got := firstSentence(c.in); got != c.want {
			t.Errorf("firstSentence(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}
