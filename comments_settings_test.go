package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A settings file with only comments says nothing, so the build runs on the
// defaults, the same as with no file.
func TestTheBuildRunsOnTheDefaultsWhenTheSettingsHoldOnlyComments(t *testing.T) {
	for name, body := range map[string]string{
		"one comment":      "# nothing set here\n",
		"several comments": "# one\n\n# two\n   \n# three\n",
	} {
		t.Run(name, func(t *testing.T) {
			// arrange
			site := t.TempDir()
			write(t, filepath.Join(site, "comments.yml"), body)
			write(t, filepath.Join(site, "posts", "mine.md"),
				"---\ndate: 2026-01-02\n---\n\n# Mine\n\n# Sentence\n\nA line.\n")
			away := t.TempDir()
			t.Chdir(away)
			out := filepath.Join(away, "site")

			// act
			var stdout, stderr bytes.Buffer
			code := run([]string{"build", "--config", filepath.Join(site, "comments.yml"),
				"--out", out}, &stdout, &stderr)

			// assert
			if code != 0 {
				t.Fatalf("the code is %d, want 0 (the error stream said: %s)", code, stderr.String())
			}
			index, err := os.ReadFile(filepath.Join(out, "index.html"))
			if err != nil {
				t.Fatalf("the built site holds no home page: %v", err)
			}
			if !strings.Contains(string(index), "Four Depths") {
				t.Error("the home page does not carry the default site title")
			}
		})
	}
}
