package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/wusher/baumkuchen/internal/bundle"
)

const embeddedPost = "---\ndate: 2026-01-02\n---\n\n# Hello\n\n# Sentence\n\nA line.\n"

// ambientPost is a post in a folder that only shares a name with the one the
// program carries.
const ambientPost = "---\ndate: 2026-01-02\n---\n\n# Ambient\n\n# Sentence\n\nA line.\n"

// starterBundle gives what a bundle of a freshly started site carries: the
// starter settings, and the starter post.
func starterBundle() *work {
	files := carried(starterSettings, map[string]string{"hello.md": embeddedPost})
	return &work{bundled: files}
}

// ambientFolder makes a working folder with no settings file and a posts
// folder that holds a post of its own, and stands in it.
func ambientFolder(t *testing.T) string {
	t.Helper()
	working := t.TempDir()
	write(t, filepath.Join(working, "posts", "ambient.md"), ambientPost)
	t.Chdir(working)
	return working
}

// embeddedWork makes the work of one command of the program that carries its
// writing.
func embeddedWork(t *testing.T, name string, values map[string]string) (*work, *bytes.Buffer, *bytes.Buffer) {
	t.Helper()
	w := starterBundle()
	var stdout, stderr bytes.Buffer
	w.out, w.err = &stdout, &stderr
	w.cmd = &commandLine{name: name, values: values}
	w.setupLog()
	return w, &stdout, &stderr
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// A program that carries a starter site builds that site, and not the posts
// folder of the folder it happens to run in.
func TestABuildReadsTheEmbeddedPostsNotTheWorkingFolder(t *testing.T) {
	// arrange
	working := ambientFolder(t)
	out := filepath.Join(working, "out")
	w, _, stderr := embeddedWork(t, "build", map[string]string{"out": out})

	// act
	err := w.build()

	// assert
	if err != nil {
		t.Fatalf("the build did not finish: %v", err)
	}
	if !exists(filepath.Join(out, "post", "hello", "index.html")) {
		t.Errorf("the embedded post is not in the build (the log said: %s)", stderr.String())
	}
	if exists(filepath.Join(out, "post", "ambient")) {
		t.Error("the post of the working folder is in the build")
	}
	if !strings.Contains(stderr.String(), "the posts come from inside the program") {
		t.Errorf("the log is %q, want the posts to come from inside the program", stderr.String())
	}
}

// The check reads the same posts the build does.
func TestACheckReadsTheEmbeddedPostsNotTheWorkingFolder(t *testing.T) {
	// arrange
	ambientFolder(t)
	w, stdout, stderr := embeddedWork(t, "check", map[string]string{})

	// act
	err := w.check()

	// assert
	if err != nil {
		t.Fatalf("the check did not finish: %v", err)
	}
	if !strings.Contains(stderr.String(), "the posts come from inside the program") {
		t.Errorf("the log is %q, want the posts to come from inside the program", stderr.String())
	}
	if !strings.Contains(stdout.String()+stderr.String(), "1 published") {
		t.Errorf("the report is %q, want the one embedded post", stdout.String())
	}
	if strings.Contains(stdout.String()+stderr.String(), "ambient") {
		t.Error("the report names the post of the working folder")
	}
}

// A bundle made from the bundle carries the embedded posts, and not the
// posts folder of the folder it was made in.
func TestARebundleCarriesTheEmbeddedPostsNotTheWorkingFolder(t *testing.T) {
	// arrange
	ambientFolder(t)
	again := filepath.Join(t.TempDir(), "again")
	w, _, _ := embeddedWork(t, "bundle", map[string]string{"out": again})

	// act
	err := w.bundle()

	// assert
	if err != nil {
		t.Fatalf("the rebundle did not finish: %v", err)
	}
	files, ok, err := bundle.Open(again)
	if err != nil || !ok {
		t.Fatalf("the rebundle carries nothing: %v", err)
	}
	names := carriedNames(t, files)
	if names["hello.md"] != 1 {
		t.Errorf("the embedded post is in the rebundle %d times, want 1: %v", names["hello.md"], names)
	}
	if names["ambient.md"] != 0 {
		t.Errorf("the post of the working folder is in the rebundle: %v", names)
	}
}

// A writer can still choose the writing on purpose: a folder on the command
// line, a folder in the environment, or a settings file that is named.
func TestADeliberateChoiceBeatsTheEmbeddedPosts(t *testing.T) {
	cases := []struct {
		name  string
		setup func(t *testing.T, working string) (string, map[string]string, string)
	}{
		{"a folder on the command line", func(t *testing.T, working string) (string, map[string]string, string) {
			return filepath.Join(working, "posts"), map[string]string{}, ""
		}},
		{"a folder in the environment", func(t *testing.T, working string) (string, map[string]string, string) {
			t.Setenv("BAUMKUCHEN_POSTS", filepath.Join(working, "posts"))
			return "", map[string]string{}, ""
		}},
		{"a settings file that is named", func(t *testing.T, working string) (string, map[string]string, string) {
			conf := filepath.Join(working, "elsewhere", settingsName)
			write(t, conf, "posts: ../posts\n")
			return "", map[string]string{"config": conf}, ""
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			// arrange
			working := ambientFolder(t)
			folder, values, _ := tc.setup(t, working)
			out := filepath.Join(working, "out")
			values["out"] = out
			w, _, stderr := embeddedWork(t, "build", values)
			w.cmd.folder = folder

			// act
			err := w.build()

			// assert
			if err != nil {
				t.Fatalf("the build did not finish: %v", err)
			}
			if !exists(filepath.Join(out, "post", "ambient", "index.html")) {
				t.Errorf("the chosen post is not in the build (the log said: %s)", stderr.String())
			}
			if exists(filepath.Join(out, "post", "hello")) {
				t.Error("the embedded post is in the build of a deliberate choice")
			}
		})
	}
}
