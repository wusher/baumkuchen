package blog

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The check says what is wrong with the posts: what is missing from them, and
// which pictures they point at that are not there.
func TestCheckFindsAMissingPicture(t *testing.T) {
	// arrange
	dir := t.TempDir()
	write(t, dir, "one.md",
		"---\ndate: 2026-01-02\n---\n\n# One\n\n# Sentence\n\n![alt](/media/nope.jpg)\n")
	site := testSite(t, dir)

	// act
	report := site.Check()

	// assert
	f := finding(report, "missing-picture")
	if f == nil {
		t.Fatalf("the check did not find the missing picture: %+v", report.Findings)
	}
	if !strings.Contains(f.Message, "nope.jpg") {
		t.Errorf("the finding does not name the picture: %q", f.Message)
	}
	if f.Level != "error" {
		t.Errorf("the finding is a %q, want an error", f.Level)
	}
}

func TestCheckIgnoresPictureMarkupInRawTextAndComments(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "one.md", `---
date: 2026-01-02
---

# One

# Sentence

<script>const i = '<img src="/media/hidden.png">';</script>

<style>p::before { content: '<img src="/media/style.png">'; }</style>

<textarea><img src="/media/textarea.png"></textarea>

<title><img src="/media/title.png"></title>

<xmp><img src="/media/xmp.png"></xmp>

<iframe><img src="/media/iframe.png"></iframe>

<noembed><img src="/media/noembed.png"></noembed>

<noframes><img src="/media/noframes.png"></noframes>

<!-- <img src="/media/comment.png"> -->

<img src="/media/missing.png">

<plaintext><img src="/media/plaintext.png">
`)

	report := testSite(t, dir).Check()
	var missing []string
	for _, f := range report.Findings {
		if f.Kind == KindMissingPicture {
			missing = append(missing, f.Message)
		}
	}
	if len(missing) != 1 || !strings.Contains(missing[0], "missing.png") {
		t.Errorf("want only missing.png reported missing, got %v", missing)
	}
}

// The placement at the end of a picture's path — #left, #right or #center —
// says where the picture sits on the page. It is not part of the name of the
// file, so a picture that is there is not reported missing, and a picture that
// is not there is named without it.
func TestCheckKnowsThePlacementIsNotTheName(t *testing.T) {
	// arrange
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "images"), 0o755); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(dir, "images"), "here.jpg", "not really a picture")
	write(t, dir, "one.md",
		"---\ndate: 2026-01-02\n---\n\n# One\n\n# Sentence\n\n"+
			"![alt](/media/here.jpg#center)\n\n![alt](/media/gone.jpg#center)\n")
	site := testSite(t, dir)

	// act
	report := site.Check()

	// assert
	for _, f := range report.Findings {
		if f.Kind == "missing-picture" && strings.Contains(f.Message, "here.jpg") {
			t.Errorf("a picture that is there is reported missing: %q", f.Message)
		}
	}
	f := finding(report, "missing-picture")
	if f == nil {
		t.Fatalf("the check did not find the missing picture: %+v", report.Findings)
	}
	if !strings.Contains(f.Message, "gone.jpg") {
		t.Errorf("the finding does not name the picture: %q", f.Message)
	}
	if strings.Contains(f.Message, "#") {
		t.Errorf("the finding carries the placement, which is not part of the name: %q", f.Message)
	}
}

// A picture in a folder of its own is looked for in that folder, with or
// without the placement.
func TestCheckFindsAPictureInAFolder(t *testing.T) {
	// arrange
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "images", "deeper"), 0o755); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(dir, "images", "deeper"), "pic.jpg", "not really a picture")
	write(t, dir, "one.md",
		"---\ndate: 2026-01-02\n---\n\n# One\n\n# Sentence\n\n![alt](/media/deeper/pic.jpg#right)\n")
	site := testSite(t, dir)

	// act
	report := site.Check()

	// assert
	if f := finding(report, "missing-picture"); f != nil {
		t.Errorf("a picture that is there is reported missing: %q", f.Message)
	}
}

// The name of a picture is the path without the placement at the end of it.
func TestPictureNameDropsThePlacement(t *testing.T) {
	cases := []struct {
		path string
		want string
	}{
		{"pic.jpg", "pic.jpg"},
		{"pic.jpg#center", "pic.jpg"},
		{"pic.jpg#left", "pic.jpg"},
		{"pic.jpg#right", "pic.jpg"},
		{"deeper/pic.jpg#right", "deeper/pic.jpg"},
	}

	for _, c := range cases {
		// act + assert
		if got := pictureName(c.path); got != c.want {
			t.Errorf("pictureName(%q) = %q, want %q", c.path, got, c.want)
		}
	}
}

// A query asks for the same picture again, and says nothing about the file,
// so it is not part of the name of the picture.
func TestPictureNameDropsTheQuery(t *testing.T) {
	cases := []struct {
		path string
		want string
	}{
		{"pic.jpg?v=2", "pic.jpg"},
		{"pic.jpg?v=2#center", "pic.jpg"},
		{"deeper/pic.jpg?w=100", "deeper/pic.jpg"},
	}

	for _, c := range cases {
		// act + assert
		if got := pictureName(c.path); got != c.want {
			t.Errorf("pictureName(%q) = %q, want %q", c.path, got, c.want)
		}
	}
}

// The name of a picture in a URL is written with the escapes of a URL, and is
// read back before the file is looked for.
func TestPictureNameReadsBackTheEscapes(t *testing.T) {
	cases := []struct {
		path string
		want string
	}{
		{"my%20pic.png", "my pic.png"},
		{"my%20pic.png#center", "my pic.png"},
		{"a%2Bb.jpg", "a+b.jpg"},
		{"100%.jpg", "100%.jpg"},
	}

	for _, c := range cases {
		// act + assert
		if got := pictureName(c.path); got != c.want {
			t.Errorf("pictureName(%q) = %q, want %q", c.path, got, c.want)
		}
	}
}

// A picture whose name holds a space is written with the escape of a space in
// the address, and it is the file with the space in its name that is looked
// for. A picture that is there is not reported missing.
func TestCheckFindsAPictureWithASpaceInItsName(t *testing.T) {
	// arrange
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "images"), 0o755); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(dir, "images"), "my pic.png", "not really a picture")
	write(t, dir, "one.md",
		"---\ndate: 2026-01-02\n---\n\n# One\n\n# Sentence\n\n![alt](/media/my%20pic.png)\n")
	site := testSite(t, dir)

	// act
	report := site.Check()

	// assert
	if f := finding(report, "missing-picture"); f != nil {
		t.Errorf("a picture whose name holds a space is reported missing: %q", f.Message)
	}
}

// A picture on another host is not ours: it is not in the images folder, and
// it is not the writing that is wrong. It is not looked for, and it is not
// reported.
func TestCheckIgnoresAPictureOnAnotherHost(t *testing.T) {
	// arrange
	dir := t.TempDir()
	write(t, dir, "one.md",
		"---\ndate: 2026-01-02\n---\n\n# One\n\n# Sentence\n\n"+
			"![alt](https://example.com/media/x.png)\n")
	site := testSite(t, dir)

	// act
	report := site.Check()

	// assert
	if f := finding(report, "missing-picture"); f != nil {
		t.Errorf("a picture on another host is reported missing: %q", f.Message)
	}
}

// A query asks for the same picture again, so the picture that is there is
// found, and the query is not part of the name of a picture that is not there.
func TestCheckIgnoresTheQueryOfAPicture(t *testing.T) {
	// arrange
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "images"), 0o755); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(dir, "images"), "pic.png", "not really a picture")
	write(t, dir, "one.md",
		"---\ndate: 2026-01-02\n---\n\n# One\n\n# Sentence\n\n"+
			"![alt](/media/pic.png?v=2)\n\n![alt](/media/gone.png?v=2)\n")
	site := testSite(t, dir)

	// act
	report := site.Check()

	// assert
	for _, f := range report.Findings {
		if f.Kind == "missing-picture" && strings.Contains(f.Message, "pic.png") {
			t.Errorf("a picture asked for with a query is reported missing: %q", f.Message)
		}
	}
	f := finding(report, "missing-picture")
	if f == nil {
		t.Fatalf("the check did not find the missing picture: %+v", report.Findings)
	}
	if !strings.Contains(f.Message, "gone.png") {
		t.Errorf("the finding does not name the picture: %q", f.Message)
	}
	if strings.Contains(f.Message, "?") {
		t.Errorf("the finding carries the query, which is not part of the name: %q", f.Message)
	}
}

// One missing picture in two depths is one thing wrong with the writing, so
// it is reported once, and the count of errors says so.
func TestCheckReportsAMissingPictureOnce(t *testing.T) {
	// arrange
	dir := t.TempDir()
	write(t, dir, "one.md",
		"---\ndate: 2026-01-02\n---\n\n# One\n\n# Sentence\n\n![alt](/media/gone.jpg)\n\n"+
			"# Paragraph\n\n![alt](/media/gone.jpg)\n")
	site := testSite(t, dir)

	// act
	report := site.Check()

	// assert
	n := 0
	for _, f := range report.Findings {
		if f.Kind == "missing-picture" {
			n++
		}
	}
	if n != 1 {
		t.Errorf("the check reports the missing picture %d time(s), want 1", n)
	}
	if report.Errors != 1 {
		t.Errorf("the report counts %d error(s), want 1", report.Errors)
	}
}

// finding gives the first finding of that kind on the report, if there is one.
func finding(report Report, kind string) *Finding {
	for i, f := range report.Findings {
		if f.Kind == kind {
			return &report.Findings[i]
		}
	}
	return nil
}

func TestCheck_SrcsetCommaInURL(t *testing.T) {
	for _, tc := range []struct {
		name, srcset string
	}{
		{"local", "/media/real,2.png 2x"},
		{"after data URL", "data:image/png;base64,AAA 1x, /media/real,2.png 2x"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			images := filepath.Join(dir, "images")
			if err := os.Mkdir(images, 0o755); err != nil {
				t.Fatal(err)
			}
			picture := write(t, images, "real,2.png", "not really a picture")
			write(t, dir, "one.md",
				"---\ndate: 2026-01-02\n---\n\n# One\n\n# Sentence\n\n"+
					`<img srcset="`+tc.srcset+`">`+"\n\n"+
					"# Paragraph\n\nText.\n\n# Short\n\nText.\n\n# Medium\n\nText.\n\n# Long\n\nText.\n")
			site := testSite(t, dir)

			if f := finding(site.Check(), KindMissingPicture); f != nil {
				t.Errorf("a picture that is there is reported missing: %q", f.Message)
			}
			if err := os.Remove(picture); err != nil {
				t.Fatal(err)
			}
			got := site.Check().Findings
			if len(got) != 1 || got[0].Kind != KindMissingPicture || !strings.Contains(got[0].Message, "real,2.png") {
				t.Errorf("want one missing picture named real,2.png, got %+v", got)
			}
		})
	}
}

func TestCheckReadsPictureNamesAsHTMLAttributes(t *testing.T) {
	for _, tc := range []struct {
		name, tag, file string
	}{
		{"src", `<img src="/media/ideas&notes.png">`, "ideas&notes.png"},
		{"srcset", `<img srcset="/media/ideas&notes.png 2x">`, "ideas&notes.png"},
		{"terminated reference", `<img src="/media/a&amp;b.png">`, "a&b.png"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			images := filepath.Join(dir, "images")
			if err := os.Mkdir(images, 0o755); err != nil {
				t.Fatal(err)
			}
			picture := pngFile(t, images, tc.file, 8, 8)
			write(t, dir, "one.md", "---\ndate: 2026-01-02\n---\n\n# One\n\n# Sentence\n\n"+tc.tag+"\n")
			site := testSite(t, dir)

			if f := finding(site.Check(), KindMissingPicture); f != nil {
				t.Errorf("a picture that is there is reported missing: %q", f.Message)
			}
			if err := os.Remove(picture); err != nil {
				t.Fatal(err)
			}
			if f := finding(site.Check(), KindMissingPicture); f == nil || !strings.Contains(f.Message, tc.file) {
				t.Errorf("want a missing picture named %q, got %+v", tc.file, f)
			}
		})
	}
}

func TestCheckPinnedOrder(t *testing.T) {
	dir := t.TempDir()
	postFile(t, dir, "bad.md", "---\npinned: true\norder: first\n---\n", "Bad")
	postFile(t, dir, "blank.md", "---\npinned: true\norder: \n---\n", "Blank")
	postFile(t, dir, "good.md", "---\npinned: true\norder: 007\n---\n", "Good")
	postFile(t, dir, "post.md", "---\norder: first\n---\n", "Post")
	write(t, dir, "empty.md", "---\npinned: true\norder: 99999999999999999999\n---\n# Empty\n")

	want := map[string]string{"bad": `"first"`, "empty": `"99999999999999999999"`}
	for _, f := range testSite(t, dir).Check().Findings {
		if f.Kind != "bad-order" {
			continue
		}
		value, ok := want[f.Slug]
		if !ok || f.Level != LevelWarning || f.File != f.Slug+".md" || !strings.Contains(f.Message, value) {
			t.Errorf("unexpected order finding: %+v", f)
		}
		delete(want, f.Slug)
	}
	if len(want) != 0 {
		t.Errorf("missing order warnings for %v", want)
	}
}
