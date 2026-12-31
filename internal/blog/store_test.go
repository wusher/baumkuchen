package blog

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/wusher/baumkuchen/internal/content"
)

// A counting source counts the times the writing is looked at.
type countingSource struct {
	content.Source
	looks int
}

func (c *countingSource) List() ([]string, error) {
	c.looks++
	return c.Source.List()
}

// A flag is on only for the words that mean yes.
func TestTruthy(t *testing.T) {
	// arrange
	yes := []string{"true", "TRUE", " yes ", "on", "1"}
	no := []string{"", "false", "no", "0", "maybe", "tru"}

	for _, v := range yes {
		// act + assert
		if !truthy(v) {
			t.Errorf("truthy(%q) = false, want true", v)
		}
	}
	for _, v := range no {
		// act + assert
		if truthy(v) {
			t.Errorf("truthy(%q) = true, want false", v)
		}
	}
}

// The store keeps three groups: what the index shows, what the build takes,
// and what cannot render at all.
func TestGroupsHoldDraftsAndIncompleteApart(t *testing.T) {
	// arrange
	dir := t.TempDir()
	postFile(t, dir, "open.md", "---\ndate: 2026-01-02\n---\n", "Open")
	postFile(t, dir, "hidden.md", "---\ndate: 2026-01-01\ndraft: true\n---\n", "Hidden")
	write(t, dir, "notes.md", "# Just A Title\n\nNo depth here.\n")
	s := NewStore(dir)

	// act
	err := s.Refresh()

	// assert
	if err != nil {
		t.Fatal(err)
	}
	if got := slugs(s.Index()); len(got) != 2 {
		t.Fatalf("index = %v, want the post and the draft", got)
	}
	if got := slugs(s.Published()); len(got) != 1 || got[0] != "open" {
		t.Errorf("published = %v, want [open]", got)
	}
	if got := slugs(s.Drafts()); len(got) != 1 || got[0] != "hidden" {
		t.Errorf("drafts = %v, want [hidden]", got)
	}
	if got := slugs(s.Incomplete()); len(got) != 1 || got[0] != "notes" {
		t.Errorf("incomplete = %v, want [notes]", got)
	}
	if _, ok := s.Get("hidden"); !ok {
		t.Error("a draft must still answer at its own URL while the server runs")
	}
	if _, ok := s.Get("notes"); ok {
		t.Error("a file with no depth must not answer at a URL")
	}
}

// A pinned page sits above every post, whatever its date, and the posts under
// it stay newest first.
func TestPinnedComesFirst(t *testing.T) {
	// arrange
	dir := t.TempDir()
	postFile(t, dir, "new.md", "---\ndate: 2026-06-01\n---\n", "Newest")
	postFile(t, dir, "old.md", "---\ndate: 2020-01-01\n---\n", "Oldest")
	postFile(t, dir, "about.md", "---\ndate: 2019-01-01\npinned: true\n---\n", "About")
	s := NewStore(dir)

	// act
	if err := s.Refresh(); err != nil {
		t.Fatal(err)
	}
	got := slugs(s.Index())

	// assert
	want := []string{"about", "new", "old"}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("order = %v, want %v", got, want)
	}
	if !s.Index()[0].Pinned {
		t.Error("the first one must be the pinned page")
	}
}

// splitPinned cuts the list where the pinned pages stop.
func TestSplitPinned(t *testing.T) {
	// arrange
	cases := []struct {
		name              string
		files             map[string]string
		wantPin, wantRest int
	}{
		{"both groups", map[string]string{
			"a.md": "---\ndate: 2026-01-02\npinned: true\n---\n",
			"b.md": "---\ndate: 2026-01-01\n---\n"}, 1, 1},
		{"all pinned", map[string]string{
			"a.md": "---\ndate: 2026-01-02\npinned: true\n---\n",
			"b.md": "---\ndate: 2026-01-01\npinned: true\n---\n"}, 2, 0},
		{"no pinned", map[string]string{
			"a.md": "---\ndate: 2026-01-02\n---\n",
			"b.md": "---\ndate: 2026-01-01\n---\n"}, 0, 2},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			for name, front := range c.files {
				postFile(t, dir, name, front, name)
			}
			s := NewStore(dir)
			if err := s.Refresh(); err != nil {
				t.Fatal(err)
			}

			// act
			pinned, rest := splitPinned(s.Index())

			// assert
			if len(pinned) != c.wantPin || len(rest) != c.wantRest {
				t.Errorf("split gave %d pinned and %d posts, want %d and %d",
					len(pinned), len(rest), c.wantPin, c.wantRest)
			}
		})
	}
}

// A folder that is not there is reported, not guessed at.
func TestStoreOnAMissingFolder(t *testing.T) {
	// arrange
	s := NewStore(filepath.Join(t.TempDir(), "no-such-folder"))

	// act
	print := s.fingerprint()
	err := s.Refresh()

	// assert
	if print != "missing" {
		t.Errorf("fingerprint = %q, want %q", print, "missing")
	}
	if err == nil {
		t.Error("reading a folder that is not there must give an error")
	}
}

// The folder is read again only when something in it changed.
func TestRefreshOnlyRereadsWhenAFileChanged(t *testing.T) {
	// arrange
	dir := t.TempDir()
	postFile(t, dir, "one.md", "---\ndate: 2026-01-01\n---\n", "One")
	s := NewStore(dir)
	if err := s.Refresh(); err != nil {
		t.Fatal(err)
	}
	first := s.Index()[0]

	// act
	if err := s.Refresh(); err != nil { // nothing changed
		t.Fatal(err)
	}
	same := s.Index()[0]
	postFile(t, dir, "two.md", "---\ndate: 2026-01-02\n---\n", "Two")
	if err := s.Refresh(); err != nil { // now something did
		t.Fatal(err)
	}

	// assert
	if same != first {
		t.Error("an unchanged folder must not be read again")
	}
	if got := len(s.Index()); got != 2 {
		t.Errorf("index holds %d, want 2 after a file was added", got)
	}
}

// The store reads every folder under the posts root, and anything in a folder
// whose name starts with an underscore is a draft, whatever it says.
func TestFoldersAndHeldBackDrafts(t *testing.T) {
	// arrange
	dir := t.TempDir()
	for _, d := range []string{"posts", "_drafts", "images", ".hidden"} {
		if err := os.MkdirAll(filepath.Join(dir, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	postFile(t, dir, "top.md", "---\ndate: 2026-01-05\n---\n", "Top")
	postFile(t, filepath.Join(dir, "posts"), "nested.md", "---\ndate: 2026-01-04\n---\n", "Nested")
	postFile(t, filepath.Join(dir, "_drafts"), "held.md", "---\ndate: 2026-01-03\n---\n", "Held")
	// it says it is ready; the folder says otherwise
	postFile(t, filepath.Join(dir, "_drafts"), "loud.md", "---\ndate: 2026-01-02\ndraft: false\n---\n", "Loud")
	postFile(t, filepath.Join(dir, ".hidden"), "unseen.md", "---\ndate: 2026-01-01\n---\n", "Unseen")
	write(t, filepath.Join(dir, "images"), "notes.md", "# Not A Post\n\n# Sentence\n\nignore me.\n")
	s := NewStore(dir)

	// act
	err := s.Refresh()

	// assert
	if err != nil {
		t.Fatal(err)
	}
	if got := slugs(s.Published()); strings.Join(got, ",") != "top,nested" {
		t.Errorf("published = %v, want [top nested]", got)
	}
	if got := slugs(s.Drafts()); strings.Join(got, ",") != "held,loud" {
		t.Errorf("drafts = %v, want both files under _drafts", got)
	}
	for _, slug := range []string{"unseen", "notes"} {
		if _, ok := s.Get(slug); ok {
			t.Errorf("%s was read from a folder that must be stepped over", slug)
		}
	}
	// a held back file still answers at its own URL while the server runs
	if _, ok := s.Get("held"); !ok {
		t.Error("a draft must still be readable locally")
	}
}

// Two files of the same name in different folders would answer at one URL.
// The first keeps it, and the store says so rather than picking in silence.
func TestSameNameInTwoFolders(t *testing.T) {
	// arrange
	// the walk is alphabetical by path, so a/ is read before b/
	dir := t.TempDir()
	for _, d := range []string{"a", "b"} {
		if err := os.MkdirAll(filepath.Join(dir, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	postFile(t, filepath.Join(dir, "a"), "twice.md", "---\ndate: 2026-01-01\n---\n", "First")
	postFile(t, filepath.Join(dir, "b"), "twice.md", "---\ndate: 2026-01-02\n---\n", "Second")
	s := NewStore(dir)

	// act
	if err := s.Refresh(); err != nil {
		t.Fatal(err)
	}
	p, ok := s.Get("twice")

	// assert
	if !ok {
		t.Fatal("the slug must still answer")
	}
	if p.Title != "First" {
		t.Errorf("the URL went to %q, want the first in the walk", p.Title)
	}
	if got := len(s.Index()); got != 1 {
		t.Errorf("the index holds %d, want 1: the other file is not shown twice", got)
	}
}

// Ten questions about the writing inside a tenth of a second are answered
// from the mark the store already holds, so the writing is looked at once and
// not once for every question.
func TestTenQuestionsReadTheWritingOnce(t *testing.T) {
	// arrange
	dir := t.TempDir()
	postFile(t, dir, "one.md", "---\ndate: 2026-01-01\n---\n", "One")
	src := &countingSource{Source: content.NewDir(dir)}
	s := NewStoreFrom(src)

	// act
	mark := ""
	for i := 0; i < 10; i++ {
		mark = s.Version()
	}

	// assert
	if src.looks != 1 {
		t.Errorf("the writing was looked at %d times for ten questions, want 1",
			src.looks)
	}
	if mark == "" {
		t.Error("the mark of the writing is empty")
	}
}

// The mark is held for a moment, and not for longer: an edit is seen as soon
// as the window has passed.
func TestTheMarkChangesWhenTheWindowHasPassed(t *testing.T) {
	// arrange
	dir := t.TempDir()
	postFile(t, dir, "one.md", "---\ndate: 2026-01-01\n---\n", "One")
	s := NewStore(dir)
	if err := s.Refresh(); err != nil {
		t.Fatal(err)
	}
	before := s.Version()

	// act
	postFile(t, dir, "two.md", "---\ndate: 2026-01-02\n---\n", "Two")
	time.Sleep(VersionWindow + 20*time.Millisecond)
	after := s.Version()

	// assert
	if before == after {
		t.Error("the mark of the writing did not change when a file was added")
	}
}

func TestPinnedOrder(t *testing.T) {
	dir := t.TempDir()
	postFile(t, dir, "about.md", "---\npinned: true\norder: 1\ndate: 2026-01-01\n---\n", "About")
	postFile(t, dir, "projects.md", "---\npinned: true\norder: 1\ndate: 2026-02-01\n---\n", "Projects")
	postFile(t, dir, "colophon.md", "---\npinned: true\norder: 2\ndate: 2026-03-01\n---\n", "Colophon")
	postFile(t, dir, "now.md", "---\npinned: true\ndate: 2026-12-01\n---\n", "Now")
	s := NewStore(dir)
	if err := s.Refresh(); err != nil {
		t.Fatal(err)
	}
	const want = "projects,about,colophon,now"
	for name, posts := range map[string][]*Post{"Index": s.Index(), "Published": s.Published()} {
		if got := strings.Join(slugs(posts), ","); got != want {
			t.Errorf("%s = %s, want %s", name, got, want)
		}
	}
}

func TestPinnedOrderValues(t *testing.T) {
	dir := t.TempDir()
	postFile(t, dir, "negative.md", "---\npinned: true\norder: -3\ndate: 2026-01-01\n---\n", "Negative")
	postFile(t, dir, "zero.md", "---\npinned: true\norder: 0\ndate: 2026-02-01\n---\n", "Zero")
	postFile(t, dir, "one.md", "---\npinned: true\norder: +1\ndate: 2026-03-01\n---\n", "One")
	postFile(t, dir, "bad.md", "---\npinned: true\norder: first\ndate: 2026-04-01\n---\n", "Bad")
	postFile(t, dir, "blank.md", "---\npinned: true\norder: \ndate: 2026-05-01\n---\n", "Blank")
	postFile(t, dir, "old.md", "---\norder: -9\ndate: 2026-06-01\n---\n", "Old")
	postFile(t, dir, "new.md", "---\ndate: 2026-07-01\n---\n", "New")
	s := NewStore(dir)
	if err := s.Refresh(); err != nil {
		t.Fatal(err)
	}
	const want = "negative,zero,one,blank,bad,new,old"
	if got := strings.Join(slugs(s.Index()), ","); got != want {
		t.Errorf("index = %s, want %s", got, want)
	}
}
