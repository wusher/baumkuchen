package main

import (
	"bytes"
	"image"
	"image/jpeg"
	"io"
	"os"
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

func TestBuildSiteImage(t *testing.T) {
	t.Chdir(t.TempDir())
	write(t, settingsName, "url: https://example.org\nbase: /blog\nimage: covers/site.jpg\n")
	write(t, "posts/x.md", "# X\n\n# Sentence\n\nA line.\n")
	var picture bytes.Buffer
	if err := jpeg.Encode(&picture, image.NewGray(image.Rect(0, 0, 8, 8)), nil); err != nil {
		t.Fatal(err)
	}
	write(t, "posts/images/covers/site.jpg", picture.String())
	var stderr bytes.Buffer
	if code := run([]string{"build"}, io.Discard, &stderr); code != 0 {
		t.Fatalf("build returned %d, stderr %q", code, stderr.String())
	}
	for _, path := range []string{"dist/index.html", "dist/post/x/index.html"} {
		page, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(page), `property="og:image" content="https://example.org/blog/media/covers/site.jpg"`) {
			t.Errorf("missing site image in %s", path)
		}
	}
}

func TestCheckSiteImage(t *testing.T) {
	t.Chdir(t.TempDir())
	write(t, "posts/x.md", "# X\n\n# Sentence\n\nA line.\n")
	write(t, "posts/images/map.svg", "<svg/>")
	for _, name := range []string{"missing.png", "map.svg", "https://away.org/photo.jpg"} {
		write(t, settingsName, "image: "+name+"\n")
		var out, stderr bytes.Buffer
		if code := run([]string{"check"}, &out, &stderr); code == 0 || !strings.Contains(out.String(), name) {
			t.Errorf("check %s returned %d, output %q, stderr %q", name, code, out.String(), stderr.String())
		}
	}
}
