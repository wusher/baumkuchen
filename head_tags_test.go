package main

import (
	"bytes"
	"io"
	"path/filepath"
	"strings"
	"testing"
)

func TestBuildRefusesURLWithFolder(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	write(t, filepath.Join(dir, "posts", "x.md"), "# X\n\n# Sentence\n\nA line.\n")
	var stderr bytes.Buffer
	code := run([]string{"build", "--url", "https://x.org/blog"}, io.Discard, &stderr)
	if code == 0 || !strings.Contains(stderr.String(), "base") {
		t.Fatalf("build returned %d, stderr %q", code, stderr.String())
	}
}

func TestBuildRefusesBadLang(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	write(t, filepath.Join(dir, settingsName), "lang: de_CH\n")
	write(t, filepath.Join(dir, "posts", "x.md"), "# X\n\n# Sentence\n\nA line.\n")
	var stderr bytes.Buffer
	code := run([]string{"build"}, io.Discard, &stderr)
	if code == 0 || !strings.Contains(stderr.String(), "lang:") {
		t.Fatalf("build returned %d, stderr %q", code, stderr.String())
	}
}
