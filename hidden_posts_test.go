package main

import (
	"bytes"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"

	"github.com/wusher/baumkuchen/internal/bundle"
)

const hiddenPost = "---\ndate: 2026-01-02\n---\n\n# Hidden\n\n# Sentence\n\nA line.\n"

// publishedCount pulls the number in "N published" out of a check report.
var publishedCount = regexp.MustCompile(`(\d+) published`)

// postFolders gives the names of the posts a build wrote, in order.
func postFolders(t *testing.T, out string) []string {
	t.Helper()
	entries, err := os.ReadDir(filepath.Join(out, "post"))
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	sort.Strings(names)
	return names
}

// A hidden markdown file, at the top of the posts or in a folder, is not a
// post. The folder on disk, the files a bundle carries and the bundle the
// writer makes agree on the index, on a direct post page and on the count the
// check gives; a plain file at the top and in a folder is still published.
func TestHiddenMarkdownIsNotAPostOnDiskOrInABundle(t *testing.T) {
	// arrange: one folder of posts, with hidden files beside the plain ones
	posts := map[string]string{
		"plain.md":         embeddedPost,
		"nested/inner.md":  embeddedPost,
		".draft.md":        hiddenPost,
		"nested/.draft.md": hiddenPost,
	}
	diskDir := t.TempDir()
	for name, body := range posts {
		write(t, filepath.Join(diskDir, "posts", filepath.FromSlash(name)), body)
	}

	// the same files carried inside a program, hidden ones too
	carriedFiles := carried(starterSettings, posts)

	// the same files put through the bundle writer, then read back
	exe := filepath.Join(t.TempDir(), "program")
	if err := os.WriteFile(exe, []byte("exe"), 0o755); err != nil {
		t.Fatal(err)
	}
	written := filepath.Join(t.TempDir(), "bundled")
	extra := map[string][]byte{settingsName: []byte(starterSettings)}
	if _, err := bundle.WriteWith(exe, written, filepath.Join(diskDir, "posts"), extra); err != nil {
		t.Fatal(err)
	}
	roundTrip, ok, err := bundle.Open(written)
	if err != nil || !ok {
		t.Fatalf("the bundle did not open: %v %v", ok, err)
	}

	run := func(label string, w *work) (count string, folders []string) {
		t.Helper()
		var stdout, stderr bytes.Buffer
		w.out, w.err = &stdout, &stderr
		w.cmd = &commandLine{name: "check", values: map[string]string{}}
		w.setupLog()
		if err := w.check(); err != nil {
			t.Fatalf("%s: the check did not finish: %v", label, err)
		}
		m := publishedCount.FindStringSubmatch(stdout.String() + stderr.String())
		if m == nil {
			t.Fatalf("%s: no count in %q", label, stdout.String()+stderr.String())
		}
		out := filepath.Join(t.TempDir(), "out")
		var bout, berr bytes.Buffer
		w.out, w.err = &bout, &berr
		w.cmd = &commandLine{name: "build", values: map[string]string{"out": out}}
		w.setupLog()
		if err := w.build(); err != nil {
			t.Fatalf("%s: the build did not finish: %v", label, err)
		}
		return m[1], postFolders(t, out)
	}

	// act
	t.Chdir(diskDir)
	diskCount, diskFolders := run("disk", &work{})
	t.Chdir(t.TempDir())
	carriedCount, carriedFolders := run("carried", &work{bundled: carriedFiles})
	roundCount, roundFolders := run("round trip", &work{bundled: roundTrip})

	// assert
	want := "inner,plain"
	for label, got := range map[string][]string{"disk": diskFolders, "carried": carriedFolders, "round trip": roundFolders} {
		if strings.Join(got, ",") != want {
			t.Errorf("%s: posts built = %v, want [%s]", label, got, want)
		}
	}
	if diskCount != "2" || carriedCount != "2" || roundCount != "2" {
		t.Errorf("published counts disk=%s carried=%s round=%s, want 2 each", diskCount, carriedCount, roundCount)
	}
}
