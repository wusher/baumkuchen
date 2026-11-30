package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A posts folder that the settings name is the only place the writing is read
// from. When it is missing, or is a file, the command stops before it builds or
// bundles: it does not fall back to the folder the settings are in, where
// unrelated Markdown would be published.
func TestAPostsSettingThatNamesNoFolderStopsTheCommand(t *testing.T) {
	cases := []struct {
		name  string
		setup func(t *testing.T, dir string)
	}{
		{"a folder that is missing", func(t *testing.T, dir string) {}},
		{"a path that is a file", func(t *testing.T, dir string) {
			write(t, filepath.Join(dir, "typo"), "not a folder")
		}},
	}
	for _, c := range cases {
		for _, command := range []string{"build", "bundle", "check"} {
			t.Run(c.name+" "+command, func(t *testing.T) {
				// arrange: settings that name posts, and Markdown that is not posts
				t.Setenv("BAUMKUCHEN_POSTS", "")
				dir := t.TempDir()
				write(t, filepath.Join(dir, "baumkuchen.yml"), "posts: typo\n")
				write(t, filepath.Join(dir, "README.md"), "# Unrelated\n")
				write(t, filepath.Join(dir, "notes.md"), embeddedPost)
				c.setup(t, dir)
				out := filepath.Join(t.TempDir(), "program")
				argv := []string{command, dir}
				if command == "bundle" {
					argv = append(argv, "--out", out)
				}

				// act
				var stdout, stderr bytes.Buffer
				got := run(argv, &stdout, &stderr)

				// assert: an error that names the setting, and nothing written
				if got == 0 {
					t.Fatalf("the command went on (stdout: %s)", stdout.String())
				}
				if !strings.Contains(stderr.String(), "posts setting names") {
					t.Errorf("the error does not name the setting: %q", stderr.String())
				}
				if _, err := os.Stat(filepath.Join(dir, "dist")); err == nil {
					t.Error("a site was written")
				}
				if _, err := os.Stat(out); err == nil {
					t.Error("a program was written")
				}
			})
		}
	}
}

// The controls: a folder the settings name that is there is read, a plain
// folder of Markdown with no settings file is still a site, and
// BAUMKUCHEN_POSTS still names the folder when the settings name none.
func TestAPostsFolderThatIsThereIsStillRead(t *testing.T) {
	t.Run("the folder the settings name", func(t *testing.T) {
		t.Setenv("BAUMKUCHEN_POSTS", "")
		dir := t.TempDir()
		write(t, filepath.Join(dir, "baumkuchen.yml"), "posts: writing\n")
		write(t, filepath.Join(dir, "writing", "one.md"), embeddedPost)
		write(t, filepath.Join(dir, "README.md"), "# Unrelated\n")

		var stdout, stderr bytes.Buffer
		if got := run([]string{"build", dir, "--quiet"}, &stdout, &stderr); got != 0 {
			t.Fatalf("the build failed (%d): %s", got, stderr.String())
		}
		if names := postFolders(t, filepath.Join(dir, "dist")); len(names) != 1 {
			t.Errorf("the posts written are %v, want only the one in writing", names)
		}
	})
	t.Run("a plain folder of Markdown", func(t *testing.T) {
		t.Setenv("BAUMKUCHEN_POSTS", "")
		dir := t.TempDir()
		write(t, filepath.Join(dir, "one.md"), embeddedPost)
		t.Chdir(dir)

		var stdout, stderr bytes.Buffer
		if got := run([]string{"build", ".", "--quiet"}, &stdout, &stderr); got != 0 {
			t.Fatalf("the build failed (%d): %s", got, stderr.String())
		}
		if names := postFolders(t, filepath.Join(dir, "dist")); len(names) != 1 {
			t.Errorf("the posts written are %v, want one", names)
		}
	})
	t.Run("the folder in the environment", func(t *testing.T) {
		posts := t.TempDir()
		write(t, filepath.Join(posts, "one.md"), embeddedPost)
		t.Setenv("BAUMKUCHEN_POSTS", posts)
		work := t.TempDir()
		t.Chdir(work)

		var stdout, stderr bytes.Buffer
		if got := run([]string{"build", "--quiet"}, &stdout, &stderr); got != 0 {
			t.Fatalf("the build failed (%d): %s", got, stderr.String())
		}
		if names := postFolders(t, filepath.Join(work, "dist")); len(names) != 1 {
			t.Errorf("the posts written are %v, want one", names)
		}
	})
}
