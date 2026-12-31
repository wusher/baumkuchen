package blog

import (
	"errors"
	"image/color"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
	"testing/fstest"

	"github.com/wusher/baumkuchen/internal/content"
)

func TestDoctorSettings(t *testing.T) {
	raw := []byte("lang: '!'\nurl: wrong\n")
	f, err := DecodeSettings(raw)
	if err != nil || f.Lang != "!" || f.URL != "wrong" || f.Title != Defaults().Title {
		t.Fatalf("decoded %+v, %v", f, err)
	}
	if _, err := Load(raw); err == nil {
		t.Fatal("Load accepted a bad language")
	}
	if _, err := DecodeSettings([]byte("typo: x")); err == nil {
		t.Fatal("accepted an unknown key")
	}
	f = File{URL: "https://example.org/", Base: "/my blog/", Links: LinksSlash}
	if got := f.PublicBase(); got != "/my%20blog" {
		t.Fatal(got)
	}
	if got := f.IndexURL(); got != "https://example.org/my%20blog/" {
		t.Fatal(got)
	}
	f.URL = ""
	if f.IndexURL() != "" {
		t.Fatal("index without an origin")
	}
}

func TestDoctorFiles(t *testing.T) {
	const url = "https://example.org"
	if FeedOff(url) != "" || FeedOff("") == "" ||
		SitemapOff(url, false) != "" || SitemapOff("", false) == "" || SitemapOff(url, true) == "" ||
		LLMSOff(true, false) != "" || LLMSOff(false, false) == "" || LLMSOff(true, true) == "" {
		t.Fatal("wrong generated files")
	}
	dir := t.TempDir()
	if HasBuild(dir) {
		t.Fatal("empty folder has a build")
	}
	if err := os.WriteFile(filepath.Join(dir, manifestName), nil, 0644); err != nil {
		t.Fatal(err)
	}
	if !HasBuild(dir) {
		t.Fatal("missed the manifest")
	}
}

func TestDoctorPictures(t *testing.T) {
	files := fstest.MapFS{
		"favicon.svg": {Data: []byte("<svg/>")},
		"good.png":    {Data: solidPNG(t, 2, 2, color.RGBA{})},
		"bad.png":     {Data: []byte("text")},
	}
	src := content.NewFS(files, "")
	if name, err := InspectFavicon(src, nil, ""); err != nil || name != "favicon.svg" {
		t.Fatalf("%q, %v", name, err)
	}
	if _, err := InspectFavicon(nil, src, "bad.png"); err == nil {
		t.Fatal("accepted a text favicon")
	}
	if CheckShareImage(files, "good.png") != nil || CheckShareImage(files, "bad.png") == nil ||
		CheckShareImage(files, "favicon.svg") == nil || !errors.Is(CheckShareImage(files, "missing.jpg"), fs.ErrNotExist) {
		t.Fatal("wrong share image result")
	}
}
