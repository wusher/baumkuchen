package blog

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// missingPictures gives the pictures the check says are not there.
func missingPictures(t *testing.T, body string, files ...string) []string {
	t.Helper()
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "images"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		write(t, filepath.Join(dir, "images"), f, "not really a picture")
	}
	write(t, dir, "one.md", "---\ndate: 2026-01-02\n---\n\n# One\n\n# Sentence\n\n"+body+"\n")
	report := testSite(t, dir).Check()
	var out []string
	for _, f := range report.Findings {
		if f.Kind == "missing-picture" {
			out = append(out, f.Message)
		}
	}
	return out
}

// Words that write /media/ without pointing at a picture are not findings:
// inline code, an address on another host, and a query that holds the text.
func TestCheckIgnoresMediaPathsThatPointAtNothing(t *testing.T) {
	cases := map[string]string{
		"inline code":   "Write `/media/example.png` to show a picture.",
		"fenced code":   "```\n![a](/media/example.png)\n```",
		"external url":  "![a](https://example.com/media/x.png) and [b](https://example.com/?next=/media/y.png)",
		"escaped text":  "A link [x](https://example.com/?q=%22/media/z.png%22) in the text.",
		"plain text":    "The folder /media/plain.png is only named here.",
		"html comment":  "<!-- <img src=\"/media/hidden.png\"> -->",
		"external link": "[doc](https://example.org/media/doc.png#left)",
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			if got := missingPictures(t, body); len(got) != 0 {
				t.Errorf("a path that points at nothing is reported: %q", got)
			}
		})
	}
}

// A picture that is there is found by name with a space, a query and a
// placement; only a picture that is truly missing raises an error.
func TestCheckReportsOnlyAGenuinelyMissingLocalPicture(t *testing.T) {
	body := "![a](/media/my%20pic.png)\n\n![b](/media/q.png?v=2)\n\n![c](/media/p.png#left)\n\n" +
		"Also `/media/code.png` and ![d](/media/gone.png)\n"
	got := missingPictures(t, body, "my pic.png", "q.png", "p.png")
	if len(got) != 1 || !strings.Contains(got[0], "gone.png") {
		t.Errorf("want only gone.png reported, got %q", got)
	}
}

// The attribute reading is real: remove it and the genuine miss is lost.
func TestMediaRefsReadsAttributesOnly(t *testing.T) {
	h := `<p>see /media/text.png and <code>/media/code.png</code></p>` +
		`<img src="/media/a%20b.png#left" alt="/media/alt.png">` +
		`<img srcset="/media/s1.png 1x, /media/s2.png 2x" src=/media/u.png>` +
		`<a href="https://example.com/media/x.png">x</a>`
	got := strings.Join(mediaRefs(h), "|")
	want := "a%20b.png#left|s1.png|s2.png|u.png"
	if got != want {
		t.Errorf("mediaRefs = %q, want %q", got, want)
	}
}

func TestCheckNamedShareImage(t *testing.T) {
	for _, tc := range []struct{ name, kind string }{
		{"missing.png", KindMissingPicture},
		{"map.svg", KindBadImage},
		{"https://away.org/photo.jpg", KindBadImage},
		{"../photo.jpg", KindBadImage},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			if err := os.Mkdir(filepath.Join(dir, "images"), 0o755); err != nil {
				t.Fatal(err)
			}
			write(t, dir, "images/map.svg", "<svg/>")
			postFile(t, dir, "one.md", "---\nimage: "+tc.name+"\n---\n", "One")
			report := testSite(t, dir).Check()
			f := finding(report, tc.kind)
			if f == nil || f.Level != LevelError || f.File != "one.md" || !strings.Contains(f.Message, tc.name) {
				t.Errorf("want an error for image %q, got %+v", tc.name, report.Findings)
			}
		})
	}
}
