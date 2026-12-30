package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// buildWith runs the build command and gives back the code it left with.
func buildWith(t *testing.T, argv ...string) (int, string, string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := run(argv, &stdout, &stderr)
	return code, stdout.String(), stderr.String()
}

// writing makes a folder of writing with one post in it.
func writing(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	write(t, filepath.Join(dir, "one.md"),
		"---\ndate: 2026-01-02\n---\n\n# One\n\n# Sentence\n\nA line.\n")
	return dir
}

// The build refuses to write the site into the writing, and says which two
// folders it compared.
func TestTheBuildRefusesToWriteTheSiteIntoTheWriting(t *testing.T) {
	// arrange
	posts := writing(t)
	out := filepath.Join(posts, "site")
	t.Chdir(t.TempDir())

	// act
	code, _, stderr := buildWith(t, "build", posts, "-o", out)

	// assert
	if code != 2 {
		t.Fatalf("the code is %d, want 2 (the error stream said: %s)", code, stderr)
	}
	if !strings.Contains(stderr, out) || !strings.Contains(stderr, posts) {
		t.Errorf("the message does not name both folders: %q", stderr)
	}
}

// The build writes nothing when it refuses, and a clean alongside it removes
// nothing either: the writing is still whole.
func TestTheBuildRefusesAndWritesNothing(t *testing.T) {
	// arrange
	posts := writing(t)
	t.Chdir(t.TempDir())

	// act
	code, _, stderr := buildWith(t, "build", posts, "-o", posts)
	cleanCode, _, cleanStderr := buildWith(t, "build", posts, "-o", posts, "--clean")

	// assert
	if code != 2 {
		t.Fatalf("the code is %d, want 2 (the error stream said: %s)", code, stderr)
	}
	if cleanCode != 2 {
		t.Fatalf("the code with --clean is %d, want 2 (the error stream said: %s)",
			cleanCode, cleanStderr)
	}
	// the writing is still there, and nothing was written into it
	if _, err := os.Stat(filepath.Join(posts, "one.md")); err != nil {
		t.Errorf("the writing is gone: %v", err)
	}
	entries, err := os.ReadDir(posts)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if e.Name() != "one.md" {
			t.Errorf("the build wrote %q into the writing", e.Name())
		}
	}
}

// The site may be written into the writing folder only under a name that
// says it is a build folder: "dist", or a name that begins with a dot.
func TestTheSiteMayGoIntoTheWritingOnlyUnderABuildName(t *testing.T) {
	// arrange
	cases := []struct {
		name string
		out  string
		want int
	}{
		{name: "a plain name", out: "site", want: 2},
		{name: "the usual name", out: "dist", want: 0},
		{name: "a hidden name", out: ".build", want: 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			// arrange
			posts := writing(t)
			out := filepath.Join(posts, c.out)
			t.Chdir(t.TempDir())

			// act
			code, _, stderr := buildWith(t, "build", posts, "-o", out)

			// assert
			if code != c.want {
				t.Fatalf("the code is %d, want %d (the error stream said: %s)",
					code, c.want, stderr)
			}
			if c.want == 0 {
				if _, err := os.Stat(filepath.Join(out, "index.html")); err != nil {
					t.Errorf("the site was not written: %v", err)
				}
			}
		})
	}
}

// The build refuses a folder that holds the writing: a clean of that folder
// would reach the writing.
func TestTheBuildRefusesAFolderThatHoldsTheWriting(t *testing.T) {
	// arrange
	posts := writing(t)
	out := filepath.Dir(posts)
	t.Chdir(t.TempDir())

	// act
	code, _, stderr := buildWith(t, "build", posts, "-o", out)

	// assert
	if code != 2 {
		t.Fatalf("the code is %d, want 2 (the error stream said: %s)", code, stderr)
	}
	if !strings.Contains(stderr, out) || !strings.Contains(stderr, posts) {
		t.Errorf("the message does not name both folders: %q", stderr)
	}
}

// Two folders side by side are the ordinary case, and the build goes ahead.
func TestTwoFoldersSideBySideAreAllowed(t *testing.T) {
	// arrange
	posts := writing(t)
	out := filepath.Join(t.TempDir(), "site")
	t.Chdir(t.TempDir())

	// act
	code, stdout, stderr := buildWith(t, "build", posts, "-o", out)

	// assert
	if code != 0 {
		t.Fatalf("the code is %d, want 0 (the error stream said: %s)", code, stderr)
	}
	if _, err := os.Stat(filepath.Join(out, "index.html")); err != nil {
		t.Errorf("the site was not written: %v", err)
	}
	if !strings.Contains(stdout, "file(s) written to") {
		t.Errorf("the summary is not on the standard output: %q", stdout)
	}
}

// A link is followed before the folders are compared, so a folder that is
// only a link is compared with the folder it points at.
func TestALinkIsFollowedBeforeTheFoldersAreCompared(t *testing.T) {
	// arrange
	real := writing(t)
	link := filepath.Join(t.TempDir(), "linked")
	if err := os.Symlink(real, link); err != nil {
		t.Skipf("links are not made here: %v", err)
	}
	t.Chdir(t.TempDir())

	// act
	code, _, stderr := buildWith(t, "build", link, "-o", link)

	// assert
	if code != 2 {
		t.Fatalf("the code is %d, want 2 (the error stream said: %s)", code, stderr)
	}
	// the message names the folder the link points at, not the link
	if !strings.Contains(stderr, real) {
		t.Errorf("the message does not name the folder the link points at: %q", stderr)
	}
}

// A link inside the writing is followed too, so a link that pretends to be
// somewhere else does not smuggle the site into the writing.
func TestALinkInsideTheWritingIsFollowed(t *testing.T) {
	// arrange
	posts := writing(t)
	inner := filepath.Join(posts, "inner")
	if err := os.MkdirAll(inner, 0o755); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(posts, "elsewhere")
	if err := os.Symlink(inner, link); err != nil {
		t.Skipf("links are not made here: %v", err)
	}
	t.Chdir(t.TempDir())

	// act
	code, _, stderr := buildWith(t, "build", posts, "-o", filepath.Join(link, "site"))

	// assert
	if code != 2 {
		t.Fatalf("the code is %d, want 2 (the error stream said: %s)", code, stderr)
	}
	// the message names the folder the link points at, not the link
	if !strings.Contains(stderr, inner) {
		t.Errorf("the message does not name the folder the link points at: %q", stderr)
	}
}

// A link that points out of the writing is followed too, so a site written
// through it lands outside the writing and is allowed.
func TestALinkOutOfTheWritingIsFollowed(t *testing.T) {
	// arrange
	posts := writing(t)
	other := t.TempDir()
	link := filepath.Join(posts, "elsewhere")
	if err := os.Symlink(other, link); err != nil {
		t.Skipf("links are not made here: %v", err)
	}
	t.Chdir(t.TempDir())

	// act
	code, _, stderr := buildWith(t, "build", posts, "-o", filepath.Join(link, "site"))

	// assert
	if code != 0 {
		t.Fatalf("the code is %d, want 0 (the error stream said: %s)", code, stderr)
	}
	if _, err := os.Stat(filepath.Join(other, "site", "index.html")); err != nil {
		t.Errorf("the site was not written where the link points: %v", err)
	}
}

// A folder that is not there yet is a folder the build makes, and the
// comparison is made against the folder that holds it.
func TestAFolderThatIsNotThereYetIsAllowed(t *testing.T) {
	// arrange
	posts := writing(t)
	out := filepath.Join(t.TempDir(), "not", "made", "yet", "site")
	t.Chdir(t.TempDir())

	// act
	code, _, stderr := buildWith(t, "build", posts, "-o", out)

	// assert
	if code != 0 {
		t.Fatalf("the code is %d, want 0 (the error stream said: %s)", code, stderr)
	}
	if _, err := os.Stat(filepath.Join(out, "index.html")); err != nil {
		t.Errorf("the site was not written: %v", err)
	}
}

// The paths are compared as they are written and as they are on disk: a
// folder named two ways is the same folder.
func TestTheSameFolderNamedTwoWaysIsTheSameFolder(t *testing.T) {
	// arrange
	posts := writing(t)
	t.Chdir(t.TempDir())

	// act
	code, _, stderr := buildWith(t, "build", posts, "-o", posts+string(filepath.Separator))

	// assert
	if code != 2 {
		t.Fatalf("the code is %d, want 2 (the error stream said: %s)", code, stderr)
	}
}

// The real command, on a folder the writer made by hand (an index and a
// stylesheet, no manifest): --clean refuses before any change, and so does a
// clean beside a manifest that names what no build writes.
func TestTheCleanBuildCommandRefusesAHandWrittenSiteWithoutChangingIt(t *testing.T) {
	// arrange
	posts := writing(t)
	out := t.TempDir()
	write(t, filepath.Join(out, "index.html"), "<h1>mine</h1>")
	if err := os.MkdirAll(filepath.Join(out, "static"), 0o755); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(out, "static", "original.css"), "body{}")
	t.Chdir(t.TempDir())

	// act
	code, _, stderr := buildWith(t, "build", posts, "-o", out, "--clean")

	// assert
	if code == 0 {
		t.Fatalf("the build with --clean must refuse (said: %s)", stderr)
	}
	for name, want := range map[string]string{
		"index.html":          "<h1>mine</h1>",
		"static/original.css": "body{}",
	} {
		raw, err := os.ReadFile(filepath.Join(out, filepath.FromSlash(name)))
		if err != nil || string(raw) != want {
			t.Errorf("%s changed: %q, %v", name, raw, err)
		}
	}
	entries, err := os.ReadDir(out)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 {
		t.Errorf("the folder holds %d entries, want the 2 the writer made", len(entries))
	}
}

// The real command, twice: the second --clean removes the generated files of
// the first and leaves the writer's file in the build folder.
func TestTheCleanBuildCommandKeepsAFileTheWriterAdded(t *testing.T) {
	// arrange
	posts := writing(t)
	out := t.TempDir()
	t.Chdir(t.TempDir())
	if code, _, stderr := buildWith(t, "build", posts, "-o", out); code != 0 {
		t.Fatalf("the first build failed: %s", stderr)
	}
	write(t, filepath.Join(out, "CNAME"), "example.org")
	write(t, filepath.Join(out, "static", "original.css"), "body{}")

	// act
	code, _, stderr := buildWith(t, "build", posts, "-o", out, "--clean")

	// assert
	if code != 0 {
		t.Fatalf("the clean build failed: %s", stderr)
	}
	for _, name := range []string{"CNAME", "static/original.css"} {
		if _, err := os.Stat(filepath.Join(out, filepath.FromSlash(name))); err != nil {
			t.Errorf("%s of the writer was removed: %v", name, err)
		}
	}
}

// --no-manifest on a folder that is not there leaves no list.
func TestNoManifestCleanBuildIntoAMissingFolder(t *testing.T) {
	// arrange
	posts := writing(t)
	out := filepath.Join(t.TempDir(), "dist")
	t.Chdir(t.TempDir())

	// act
	code, _, stderr := buildWith(t, "build", posts, "-o", out, "--clean", "--no-manifest")

	// assert
	if code != 0 {
		t.Fatalf("code %d: %s", code, stderr)
	}
	if _, err := os.Stat(filepath.Join(out, "index.html")); err != nil {
		t.Errorf("index.html: %v", err)
	}
	if _, err := os.Stat(filepath.Join(out, ".baumkuchen-build")); !os.IsNotExist(err) {
		t.Errorf("the list is there: %v", err)
	}
}

// --clean --no-manifest on an earlier normal build removes the stale pages;
// a later plain --clean then refuses the folder and removes nothing.
func TestNoManifestAfterANormalBuildThenCleanRefuses(t *testing.T) {
	// arrange
	posts := writing(t)
	write(t, filepath.Join(posts, "two.md"),
		"---\ndate: 2026-01-03\n---\n\n# Two\n\n# Sentence\n\nA line.\n")
	out := t.TempDir()
	t.Chdir(t.TempDir())
	if code, _, e := buildWith(t, "build", posts, "-o", out); code != 0 {
		t.Fatal(e)
	}
	stale := filepath.Join(out, "post", "two", "index.html")
	if _, err := os.Stat(stale); err != nil {
		t.Fatalf("no page for two: %v", err)
	}
	if err := os.Remove(filepath.Join(posts, "two.md")); err != nil {
		t.Fatal(err)
	}

	// act
	code, _, stderr := buildWith(t, "build", posts, "-o", out, "--clean", "--no-manifest")

	// assert
	if code != 0 {
		t.Fatalf("code %d: %s", code, stderr)
	}
	if _, err := os.Stat(stale); !os.IsNotExist(err) {
		t.Errorf("the stale page is still there: %v", err)
	}
	if _, err := os.Stat(filepath.Join(out, ".baumkuchen-build")); !os.IsNotExist(err) {
		t.Errorf("the list is there: %v", err)
	}
	code, _, _ = buildWith(t, "build", posts, "-o", out, "--clean")
	if code == 0 {
		t.Fatal("--clean on a folder with no list must refuse")
	}
	if _, err := os.Stat(filepath.Join(out, "index.html")); err != nil {
		t.Errorf("the refused clean removed index.html: %v", err)
	}
}

// --clean alone keeps the list.
func TestCleanWithoutNoManifestKeepsTheList(t *testing.T) {
	// arrange
	posts := writing(t)
	out := filepath.Join(t.TempDir(), "dist")
	t.Chdir(t.TempDir())

	// act
	code, _, stderr := buildWith(t, "build", posts, "-o", out, "--clean")

	// assert
	if code != 0 {
		t.Fatalf("code %d: %s", code, stderr)
	}
	if _, err := os.Stat(filepath.Join(out, ".baumkuchen-build")); err != nil {
		t.Errorf("the list is missing: %v", err)
	}
}

// Two builds of the same writing give the same files, byte for byte, the
// manifest included.
func TestTwoBuildsAreByteIdentical(t *testing.T) {
	// arrange
	posts := writing(t)
	t.Chdir(t.TempDir())
	outs := [2]string{filepath.Join(t.TempDir(), "a"), filepath.Join(t.TempDir(), "b")}

	// act
	files := [2]map[string]string{}
	for i, out := range outs {
		if code, _, stderr := buildWith(t, "build", posts, "-o", out); code != 0 {
			t.Fatalf("build %d: %d %s", i, code, stderr)
		}
		files[i] = map[string]string{}
		err := filepath.Walk(out, func(p string, info os.FileInfo, err error) error {
			if err != nil || info.IsDir() {
				return err
			}
			b, rerr := os.ReadFile(p)
			rel, _ := filepath.Rel(out, p)
			files[i][rel] = string(b)
			return rerr
		})
		if err != nil {
			t.Fatal(err)
		}
	}

	// assert
	if _, ok := files[0][".baumkuchen-build"]; !ok {
		t.Error("manifest missing")
	}
	if len(files[0]) != len(files[1]) {
		t.Errorf("file counts differ: %d, %d", len(files[0]), len(files[1]))
	}
	for rel, x := range files[0] {
		y, ok := files[1][rel]
		if !ok || x != y {
			t.Errorf("%s differs between builds", rel)
		}
	}
}

func TestCleanRemovesLLMS(t *testing.T) {
	posts := writing(t)
	out := filepath.Join(t.TempDir(), "site")
	config := filepath.Join(posts, settingsName)
	write(t, config, "llms: true\nurl: https://example.org\nbase: /blog\n")
	if code, _, stderr := buildWith(t, "build", posts, "-o", out); code != 0 {
		t.Fatal(stderr)
	}
	path := filepath.Join(out, "llms.txt")
	body, err := os.ReadFile(path)
	if err != nil || !strings.Contains(string(body), "https://example.org/blog/post/one") {
		t.Fatalf("expected llms.txt with the configured address, got %s, %v", body, err)
	}
	write(t, config, "llms: false\n")
	if code, _, stderr := buildWith(t, "build", posts, "-o", out, "--clean"); code != 0 {
		t.Fatal(stderr)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Errorf("expected --clean to remove llms.txt, got %v", err)
	}
}
