package main

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

func TestThemeColorsMatchThePaperBeforePaint(t *testing.T) {
	layout, err := os.ReadFile("templates/layout.html")
	if err != nil {
		t.Fatal(err)
	}
	css, err := os.ReadFile("static/style.css")
	if err != nil {
		t.Fatal(err)
	}

	before, after, ok := strings.Cut(string(layout), "<script>")
	if !ok || !strings.Contains(after, `</script>`) || strings.Contains(before, `rel="stylesheet"`) {
		t.Fatal("the theme script must run before the stylesheet")
	}
	if !regexp.MustCompile(`<html\b[^>]*\sdata-theme="auto"`).MatchString(before) {
		t.Error("the page must start in auto before the theme script runs")
	}
	if !strings.Contains(before, `<meta name="color-scheme" content="light dark">`) {
		t.Error("missing light and dark color schemes before the theme script")
	}

	// The script reads the light tag first and the dark tag second.
	tags := regexp.MustCompile(`<meta name="theme-color" media="\(prefers-color-scheme: (light|dark)\)" content="([^"]+)">`).FindAllStringSubmatch(before, -1)
	if len(tags) != 2 || tags[0][1] != "light" || tags[1][1] != "dark" {
		t.Fatal("expected light and dark theme colors before the theme script")
	}
	for i, token := range []string{"--paper", "--dark-paper"} {
		match := regexp.MustCompile(token + `:\s*(#[0-9a-fA-F]+);`).FindSubmatch(css)
		if match == nil {
			t.Fatalf("missing %s in static/style.css", token)
		}
		if tags[i][2] != string(match[1]) {
			t.Errorf("%s theme color is %s, want %s from %s", tags[i][1], tags[i][2], match[1], token)
		}
	}
}
