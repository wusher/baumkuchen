package blog

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/wusher/baumkuchen/internal/content"
)

// The build leaves a manifest behind: the list of the files it wrote, one on
// each line, relative to the folder of the build.
func TestTheBuildLeavesAManifest(t *testing.T) {
	// arrange
	site, _ := siteWithPosts(t)
	out := t.TempDir()

	// act
	if _, err := site.Export(out); err != nil {
		t.Fatal(err)
	}

	// assert
	raw, err := os.ReadFile(filepath.Join(out, ".baumkuchen-build"))
	if err != nil {
		t.Fatalf("the manifest is not there: %v", err)
	}
	lines := strings.Split(strings.TrimRight(string(raw), "\n"), "\n")
	if len(lines) < 6 {
		t.Fatalf("the manifest holds %d line(s), want at least 6: %s", len(lines), raw)
	}
	for _, want := range []string{
		"index.html",
		"404.html",
		"post/open/index.html",
		"static/style.css",
		"static/app.js",
		"media/pic.jpg",
	} {
		found := false
		for _, line := range lines {
			if line == want {
				found = true
			}
		}
		if !found {
			t.Errorf("the manifest does not name %q:\n%s", want, raw)
		}
	}
	// and every line names a file that is there
	for _, line := range lines {
		if _, err := os.Stat(filepath.Join(out, filepath.FromSlash(line))); err != nil {
			t.Errorf("the manifest names %q, which is not there: %v", line, err)
		}
	}
}

// A build with no picture still leaves a manifest: it is still a build, and
// its clean must know it is one.
func TestTheManifestIsWrittenWhenThereAreNoPictures(t *testing.T) {
	// arrange
	dir := t.TempDir()
	postFile(t, dir, "one.md", "---\ndate: 2026-01-01\n---\n", "One")
	site := testSite(t, dir)
	out := t.TempDir()

	// act
	if _, err := site.Export(out); err != nil {
		t.Fatal(err)
	}

	// assert
	raw, err := os.ReadFile(filepath.Join(out, ".baumkuchen-build"))
	if err != nil {
		t.Fatalf("the manifest is not there: %v", err)
	}
	if !strings.Contains(string(raw), "index.html") {
		t.Errorf("the manifest does not name the index:\n%s", raw)
	}
}

// The clean removes the files of the build and leaves everything else alone.
func TestTheCleanRemovesOnlyWhatTheManifestNames(t *testing.T) {
	// arrange
	site, _ := siteWithPosts(t)
	out := t.TempDir()
	if _, err := site.Export(out); err != nil {
		t.Fatal(err)
	}
	// a file of the writer's own, in the folder of the build and inside it
	write(t, out, "CNAME", "example.com\n")
	write(t, filepath.Join(out, "post"), "notes.md", "a note of the writer's")

	// act
	if err := CleanBuild(out); err != nil {
		t.Fatal(err)
	}

	// assert
	for _, gone := range []string{"index.html", "404.html", "post/open/index.html",
		"static/style.css", "media/pic.jpg"} {
		if _, err := os.Stat(filepath.Join(out, filepath.FromSlash(gone))); err == nil {
			t.Errorf("%s is still there: the clean did not remove it", gone)
		}
	}
	// the files of the writer's own are still there
	if _, err := os.Stat(filepath.Join(out, "CNAME")); err != nil {
		t.Errorf("the clean took a file that was not the build's: %v", err)
	}
	if _, err := os.Stat(filepath.Join(out, "post", "notes.md")); err != nil {
		t.Errorf("the clean took a file that was not the build's: %v", err)
	}
}

// put writes a file in a folder, making the folders on the way.
func put(t *testing.T, dir, name, body string) string {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// The clean can be run twice over the same folder: the second run finds
// nothing of the build to remove and leaves the writer's files alone.
func TestTheCleanCanBeRunTwice(t *testing.T) {
	// arrange
	site, _ := siteWithPosts(t)
	out := t.TempDir()
	if _, err := site.Export(out); err != nil {
		t.Fatal(err)
	}
	put(t, out, "CNAME", "example.com\n")
	put(t, filepath.Join(out, "post"), "notes.md", "a note of the writer's")

	// act
	if err := CleanBuild(out); err != nil {
		t.Fatal(err)
	}
	second := CleanBuild(out)

	// assert
	if second != nil {
		t.Errorf("the second clean gave an error: %v", second)
	}
	if _, err := os.Stat(filepath.Join(out, "CNAME")); err != nil {
		t.Errorf("the clean took a file that was not the build's: %v", err)
	}
	if _, err := os.Stat(filepath.Join(out, "post", "notes.md")); err != nil {
		t.Errorf("the clean took a file that was not the build's: %v", err)
	}
}

// The clean leaves the manifest behind, and empty: the folder is still a
// build, so a second clean knows what it is and removes nothing.
func TestTheCleanLeavesAnEmptyManifestBehind(t *testing.T) {
	// arrange
	site, _ := siteWithPosts(t)
	out := t.TempDir()
	if _, err := site.Export(out); err != nil {
		t.Fatal(err)
	}

	// act
	if err := CleanBuild(out); err != nil {
		t.Fatal(err)
	}

	// assert
	raw, err := os.ReadFile(filepath.Join(out, ".baumkuchen-build"))
	if err != nil {
		t.Fatalf("the manifest is gone: %v", err)
	}
	if len(raw) != 0 {
		t.Errorf("the manifest still names files: %s", raw)
	}
}

// The favicon of a build is a file of the build, so the clean removes it:
// the old clean left it behind, and the browser kept showing the old one.
func TestTheCleanRemovesTheFaviconOfTheBuild(t *testing.T) {
	// arrange
	dir := t.TempDir()
	postFile(t, dir, "one.md", "---\ndate: 2026-01-01\n---\n", "One")
	put(t, dir, "favicon.svg", "<svg></svg>")
	site := testSite(t, dir)
	out := t.TempDir()
	if _, err := site.Export(out); err != nil {
		t.Fatal(err)
	}
	icon := filepath.Join(out, "favicon.svg")
	if _, err := os.Stat(icon); err != nil {
		t.Fatalf("the build did not write the favicon: %v", err)
	}

	// act
	if err := CleanBuild(out); err != nil {
		t.Fatal(err)
	}

	// assert
	if _, err := os.Stat(icon); err == nil {
		t.Error("the favicon of the build is still there: the clean left it behind")
	}
}

// A folder that holds files but no manifest is not a build, and is not
// emptied.
func TestTheCleanRefusesAFolderWithNoManifest(t *testing.T) {
	// arrange
	out := t.TempDir()
	write(t, out, "something.txt", "not a build")

	// act
	err := CleanBuild(out)

	// assert
	if err == nil {
		t.Fatal("the clean must refuse a folder that is not a build")
	}
	if _, statErr := os.Stat(filepath.Join(out, "something.txt")); statErr != nil {
		t.Error("the file was removed even though the clean refused")
	}
}

// A manifest that names a file outside the build is refused, and nothing is
// removed at all.
func TestTheCleanRefusesAManifestThatClimbsOut(t *testing.T) {
	// arrange
	out := t.TempDir()
	write(t, out, ".baumkuchen-build", "index.html\n../outside.txt\n")
	write(t, out, "index.html", "a page")
	outside := filepath.Join(filepath.Dir(out), "outside.txt")
	if err := os.WriteFile(outside, []byte("not the build's"), 0o644); err != nil {
		t.Fatal(err)
	}
	defer os.Remove(outside)

	// act
	err := CleanBuild(out)

	// assert
	if err == nil {
		t.Fatal("the clean must refuse a manifest that climbs out")
	}
	if _, statErr := os.Stat(filepath.Join(out, "index.html")); statErr != nil {
		t.Error("a file was removed even though the clean refused")
	}
	if _, statErr := os.Stat(outside); statErr != nil {
		t.Error("a file outside the build was removed")
	}
}

// A manifest that names an absolute path is refused, and nothing is removed
// at all.
func TestTheCleanRefusesAManifestWithAnAbsolutePath(t *testing.T) {
	// arrange
	out := t.TempDir()
	write(t, out, ".baumkuchen-build", "index.html\n/etc/passwd\n")
	write(t, out, "index.html", "a page")

	// act
	err := CleanBuild(out)

	// assert
	if err == nil {
		t.Fatal("the clean must refuse a manifest with an absolute path")
	}
	if _, statErr := os.Stat(filepath.Join(out, "index.html")); statErr != nil {
		t.Error("a file was removed even though the clean refused")
	}
}

// A manifest that names a file reached through a link out of the build is
// refused: the link could point anywhere.
func TestTheCleanRefusesAManifestThatGoesThroughALink(t *testing.T) {
	// arrange
	out := t.TempDir()
	other := t.TempDir()
	link := filepath.Join(out, "away")
	if err := os.Symlink(other, link); err != nil {
		t.Skipf("links are not made here: %v", err)
	}
	write(t, out, ".baumkuchen-build", "index.html\naway/secret.txt\n")
	write(t, out, "index.html", "a page")
	write(t, other, "secret.txt", "not the build's")

	// act
	err := CleanBuild(out)

	// assert
	if err == nil {
		t.Fatal("the clean must refuse a manifest that goes through a link")
	}
	if _, statErr := os.Stat(filepath.Join(other, "secret.txt")); statErr != nil {
		t.Error("a file outside the build was removed")
	}
	if _, statErr := os.Stat(filepath.Join(out, "index.html")); statErr != nil {
		t.Error("a file was removed even though the clean refused")
	}
}

// A folder that still holds a file of the writer's is not emptied: only the
// files the build wrote go.
func TestTheCleanDoesNotEmptyAFolderThatHoldsMore(t *testing.T) {
	// arrange
	site, _ := siteWithPosts(t)
	out := t.TempDir()
	if _, err := site.Export(out); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(out, "post"), "notes.md", "a note of the writer's")

	// act
	if err := CleanBuild(out); err != nil {
		t.Fatal(err)
	}

	// assert
	// the folder of the posts is still there, holding the writer's file
	if _, err := os.Stat(filepath.Join(out, "post", "notes.md")); err != nil {
		t.Errorf("the clean took a file that was not the build's: %v", err)
	}
	// and the page of the build is gone
	if _, err := os.Stat(filepath.Join(out, "post", "open", "index.html")); err == nil {
		t.Error("the page of the build is still there")
	}
	// and the folder of the post itself is gone, it holds nothing
	if _, err := os.Stat(filepath.Join(out, "post", "open")); err == nil {
		t.Error("the empty folder of the post is still there")
	}
}

// The clean removes no more than the files of the build: a folder of files
// the writer made beside them is left whole.
func TestTheCleanLeavesAFolderOfTheWriterAlone(t *testing.T) {
	// arrange
	site, _ := siteWithPosts(t)
	out := t.TempDir()
	if _, err := site.Export(out); err != nil {
		t.Fatal(err)
	}
	put(t, filepath.Join(out, "post", "notes"), "deep.md", "the writer's own")

	// act
	if err := CleanBuild(out); err != nil {
		t.Fatal(err)
	}

	// assert
	if _, err := os.Stat(filepath.Join(out, "post", "notes", "deep.md")); err != nil {
		t.Errorf("the clean took a file that was not the build's: %v", err)
	}
}

// snapshot gives every path under dir, with what each one holds.
func snapshot(t *testing.T, dir string) map[string]string {
	t.Helper()
	got := map[string]string{}
	err := filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(dir, path)
		if d.IsDir() {
			got[rel+"/"] = ""
			return nil
		}
		if d.Type()&os.ModeSymlink != 0 {
			to, _ := os.Readlink(path)
			got[rel] = "link:" + to
			return nil
		}
		raw, err := os.ReadFile(path)
		got[rel] = string(raw)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func sameSnapshot(t *testing.T, before, after map[string]string) {
	t.Helper()
	for name, body := range before {
		if got, ok := after[name]; !ok || got != body {
			t.Errorf("%q changed: was %q, now %q (present %v)", name, body, got, ok)
		}
	}
	for name := range after {
		if _, ok := before[name]; !ok {
			t.Errorf("%q appeared", name)
		}
	}
}

// A folder with a hand-written index and a stylesheet of the writer's, and no
// manifest, is not a build: the clean refuses before it changes anything.
func TestTheCleanRefusesAHandWrittenSiteBeforeChangingAnything(t *testing.T) {
	// arrange
	out := t.TempDir()
	write(t, out, "index.html", "<h1>mine</h1>")
	if err := os.MkdirAll(filepath.Join(out, "static"), 0o755); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(out, "static"), "original.css", "body{}")
	before := snapshot(t, out)

	// act
	err := CleanBuild(out)

	// assert
	if err == nil {
		t.Fatal("the clean must refuse a hand-written site")
	}
	sameSnapshot(t, before, snapshot(t, out))
}

// A manifest the writer made by hand cannot name what no build writes: the
// writer's notes, the settings, the manifest itself, a file of a folder the
// build does not use, a path that is not plain. The whole list is refused and
// every file stays, the good lines included.
func TestTheCleanRefusesAManifestThatNamesWhatNoBuildWrites(t *testing.T) {
	bad := []string{
		"notes.md",
		"baumkuchen.yml",
		".baumkuchen-build",
		"posts/one.md",
		"post/one.md",
		"post/one/two/index.html",
		"post//index.html",
		"post/one/page.html",
		"static",
		"media",
		"favicon.txt",
		"./index.html",
		"static//original.css",
		"static/./original.css",
		"static/sub/../original.css",
		"static/",
		"index.html/",
	}
	for _, line := range bad {
		t.Run(line, func(t *testing.T) {
			// arrange
			out := t.TempDir()
			write(t, out, "index.html", "mine")
			write(t, out, "notes.md", "mine")
			write(t, out, "baumkuchen.yml", "mine")
			if err := os.MkdirAll(filepath.Join(out, "static", "sub"), 0o755); err != nil {
				t.Fatal(err)
			}
			write(t, filepath.Join(out, "static"), "original.css", "mine")
			write(t, out, ".baumkuchen-build", "index.html\n"+line+"\n")
			before := snapshot(t, out)

			// act
			err := CleanBuild(out)

			// assert
			if err == nil {
				t.Fatalf("the clean must refuse a manifest that names %q", line)
			}
			sameSnapshot(t, before, snapshot(t, out))
		})
	}
}

// A name with a NUL, and one that is plain but belongs to no build, are
// refused with nothing removed.
func TestTheCleanRefusesAManifestWithANulName(t *testing.T) {
	// arrange
	out := t.TempDir()
	write(t, out, "index.html", "mine")
	write(t, out, ".baumkuchen-build", "index.html\nstatic/a\x00b\n")
	before := snapshot(t, out)

	// act
	err := CleanBuild(out)

	// assert
	if err == nil {
		t.Fatal("the clean must refuse a name with a NUL")
	}
	sameSnapshot(t, before, snapshot(t, out))
}

// A manifest line that names a folder is refused before the first removal:
// a clean that stopped half way would leave a build that is neither whole nor
// empty.
func TestTheCleanRefusesAManifestLineThatIsAFolder(t *testing.T) {
	// arrange
	out := t.TempDir()
	write(t, out, "index.html", "page")
	write(t, out, "404.html", "page")
	if err := os.MkdirAll(filepath.Join(out, "static", "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(out, "static", "sub"), "mine.css", "mine")
	write(t, out, ".baumkuchen-build", "404.html\nindex.html\nstatic/sub\n")
	before := snapshot(t, out)

	// act
	err := CleanBuild(out)

	// assert
	if err == nil {
		t.Fatal("the clean must refuse a line that is a folder")
	}
	sameSnapshot(t, before, snapshot(t, out))
}

// A line that is a link in the build is removed as a link: the file it points
// at, outside the build, stays.
func TestTheCleanRemovesALinkAndNotWhatItPointsAt(t *testing.T) {
	// arrange
	out := t.TempDir()
	outside := filepath.Join(t.TempDir(), "precious.txt")
	if err := os.WriteFile(outside, []byte("not the build's"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(out, "static"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(out, "static", "app.js")); err != nil {
		t.Skipf("links are not made here: %v", err)
	}
	write(t, out, ".baumkuchen-build", "static/app.js\n")

	// act
	err := CleanBuild(out)

	// assert
	if err != nil {
		t.Fatal(err)
	}
	if raw, err := os.ReadFile(outside); err != nil || string(raw) != "not the build's" {
		t.Errorf("the file outside the build changed: %q, %v", raw, err)
	}
	if _, err := os.Lstat(filepath.Join(out, "static", "app.js")); err == nil {
		t.Error("the link is still there")
	}
}

// A manifest that is a link is refused by the clean and by the build, before
// anything is written: writing the list would go through the link and
// overwrite a file that is not the build's.
func TestAManifestThatIsALinkIsRefusedBeforeAnyChange(t *testing.T) {
	for _, command := range []string{"clean", "build", "draftless build"} {
		t.Run(command, func(t *testing.T) {
			// arrange
			site, _ := siteWithPosts(t)
			out := t.TempDir()
			outside := filepath.Join(t.TempDir(), "precious.txt")
			if err := os.WriteFile(outside, []byte("not the build's"), 0o644); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(outside, filepath.Join(out, ".baumkuchen-build")); err != nil {
				t.Skipf("links are not made here: %v", err)
			}
			write(t, out, "index.html", "mine")
			before := snapshot(t, out)

			// act
			var err error
			if command == "clean" {
				err = CleanBuild(out)
			} else {
				_, err = site.ExportWith(out, command == "build")
			}

			// assert
			if err == nil {
				t.Fatal("a manifest that is a link must be refused")
			}
			if raw, rerr := os.ReadFile(outside); rerr != nil || string(raw) != "not the build's" {
				t.Errorf("the file the link points at changed: %q, %v", raw, rerr)
			}
			sameSnapshot(t, before, snapshot(t, out))
		})
	}
}

// A manifest that is a folder is refused the same way.
func TestAManifestThatIsAFolderIsRefusedBeforeAnyChange(t *testing.T) {
	// arrange
	site, _ := siteWithPosts(t)
	out := t.TempDir()
	if err := os.Mkdir(filepath.Join(out, ".baumkuchen-build"), 0o755); err != nil {
		t.Fatal(err)
	}
	before := snapshot(t, out)

	// act
	_, err := site.Export(out)

	// assert
	if err == nil {
		t.Fatal("a manifest that is a folder must be refused")
	}
	sameSnapshot(t, before, snapshot(t, out))
}

// The manifest is written whole and no scratch file stays behind.
func TestTheManifestLeavesNoScratchFile(t *testing.T) {
	// arrange
	site, _ := siteWithPosts(t)
	out := t.TempDir()

	// act
	if _, err := site.Export(out); err != nil {
		t.Fatal(err)
	}
	if err := CleanBuild(out); err != nil {
		t.Fatal(err)
	}

	// assert
	entries, err := os.ReadDir(out)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if strings.Contains(e.Name(), ".tmp-") {
			t.Errorf("a scratch file stayed behind: %s", e.Name())
		}
	}
}

// A build that is a build the program wrote, with a stale page of a post
// that is gone and a file the writer added, is cleaned: the generated files
// go, the writer's files stay.
func TestTheCleanRemovesAStalePostPageAndKeepsTheWritersFiles(t *testing.T) {
	// arrange
	site, _ := siteWithPosts(t)
	out := t.TempDir()
	if _, err := site.Export(out); err != nil {
		t.Fatal(err)
	}
	// a page of an earlier build, for a post that is gone now
	if err := os.MkdirAll(filepath.Join(out, "post", "gone"), 0o755); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(out, "post", "gone"), "index.html", "old")
	raw, err := os.ReadFile(filepath.Join(out, ".baumkuchen-build"))
	if err != nil {
		t.Fatal(err)
	}
	write(t, out, ".baumkuchen-build", string(raw)+"post/gone/index.html\n")
	write(t, out, "CNAME", "example.org")
	write(t, filepath.Join(out, "static"), "mine.css", "mine")
	write(t, filepath.Join(out, "post", "gone"), "extra.txt", "mine")

	// act
	err = CleanBuild(out)

	// assert
	if err != nil {
		t.Fatal(err)
	}
	for _, gone := range []string{"index.html", "404.html", "static/style.css",
		"post/open/index.html", "post/gone/index.html"} {
		if _, err := os.Lstat(filepath.Join(out, filepath.FromSlash(gone))); err == nil {
			t.Errorf("%s is still there", gone)
		}
	}
	for _, kept := range []string{"CNAME", "static/mine.css", "post/gone/extra.txt"} {
		if _, err := os.Lstat(filepath.Join(out, filepath.FromSlash(kept))); err != nil {
			t.Errorf("%s of the writer was removed: %v", kept, err)
		}
	}
}

func TestSitemapRemoval(t *testing.T) {
	for _, change := range []string{"clean", "block", "unset url"} {
		t.Run(change, func(t *testing.T) {
			site, _ := siteWithPosts(t)
			site.origin = "https://example.org"
			out := t.TempDir()
			if _, err := site.Export(out); err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(out, "sitemap.xml")
			if _, err := os.Stat(path); err != nil {
				t.Fatal(err)
			}
			if change == "clean" {
				if err := CleanBuild(out); err != nil {
					t.Fatal(err)
				}
			} else {
				if change == "block" {
					site.blockRobots = true
				} else {
					site.origin = ""
				}
				if _, err := site.ExportWith(out, true); err != nil {
					t.Fatal(err)
				}
			}
			if _, err := os.Stat(path); !os.IsNotExist(err) {
				t.Errorf("expected sitemap removal, got %v", err)
			}
		})
	}
}

func TestKeepUnlistedSitemap(t *testing.T) {
	site, _ := siteWithPosts(t)
	out := t.TempDir()
	if _, err := site.Export(out); err != nil {
		t.Fatal(err)
	}
	path := write(t, out, "sitemap.xml", "mine")
	var warnings strings.Builder
	site.warn.SetOutput(&warnings)
	if _, err := site.Export(out); err != nil {
		t.Fatal(err)
	}
	if readFile(t, path) != "mine" || strings.Count(warnings.String(), "sitemap.xml") != 1 {
		t.Errorf("expected own sitemap and one warning, got %q", warnings.String())
	}
	if err := CleanBuild(out); err != nil {
		t.Fatal(err)
	}
	if readFile(t, path) != "mine" {
		t.Error("clean changed own sitemap")
	}
}

func TestLLMSRemoval(t *testing.T) {
	for _, block := range []bool{false, true} {
		site, _ := siteWithPosts(t)
		site.origin, site.llmsEnabled = "https://example.org", true
		out := t.TempDir()
		path := filepath.Join(out, "llms.txt")
		if _, err := site.Export(out); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(path); err != nil {
			t.Fatal(err)
		}
		if block {
			site.blockRobots = true
		} else {
			site.llmsEnabled = false
		}
		if _, err := site.Export(out); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Fatalf("expected llms.txt removal with block=%t, got %v", block, err)
		}
		write(t, out, "llms.txt", "mine")
		if _, err := site.Export(out); err != nil {
			t.Fatal(err)
		}
		if readFile(t, path) != "mine" {
			t.Error("changed an unlisted llms.txt")
		}
	}
}

func TestRebuildRemovesStaleIcons(t *testing.T) {
	posts, out := t.TempDir(), t.TempDir()
	postFile(t, posts, "one.md", "---\ndate: 2026-01-01\n---\n", "One")
	touch := pngFile(t, posts, "apple-touch-icon.png", 180, 180)
	write(t, posts, "favicon.svg", "<svg/>")
	if _, err := testSite(t, posts).Export(out); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(touch); err != nil {
		t.Fatal(err)
	}
	picture := pngFile(t, posts, "favicon.png", 32, 32)
	root := os.DirFS("../..")
	site, err := New(Config{Content: content.NewDir(posts), Templates: root, Static: root, Favicon: "favicon.png"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := site.Export(out); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"apple-touch-icon.png", "favicon.svg"} {
		if _, err := os.Stat(filepath.Join(out, name)); !os.IsNotExist(err) {
			t.Errorf("expected %s removal, got %v", name, err)
		}
	}
	if readFile(t, filepath.Join(out, "favicon.png")) != readFile(t, picture) {
		t.Error("expected the new favicon")
	}
}

func TestRebuildKeepsUnlistedIcon(t *testing.T) {
	site, _ := siteWithPosts(t)
	out := t.TempDir()
	if _, err := site.Export(out); err != nil {
		t.Fatal(err)
	}
	path := write(t, out, "favicon.ico", "mine")
	var warnings strings.Builder
	site.warn.SetOutput(&warnings)
	if _, err := site.Export(out); err != nil {
		t.Fatal(err)
	}
	if readFile(t, path) != "mine" || strings.Count(warnings.String(), "favicon.ico") != 1 {
		t.Errorf("expected own icon and one warning, got %q", warnings.String())
	}
}
