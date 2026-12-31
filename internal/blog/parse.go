// How a markdown file becomes a post: the five depth names, the front matter,
// the block markers, and the walk that cuts a file into depths.
package blog

import (
	"bytes"
	"fmt"
	"html/template"
	"maps"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/wusher/baumkuchen/internal/content"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/extension"
	gmhtml "github.com/yuin/goldmark/renderer/html"
)

// A post is published when it holds one or more of these depth sections. The
// order of this list is the order of the depth slider, whichever ones a post
// carries. Missing keeps the rest, for the startup log.
var levelSpec = []struct {
	Key   string
	Head  string // the normalized H2 text that the file must contain
	Label string
}{
	{"sentence", "sentence", "Sentence"},
	{"paragraph", "paragraph", "Paragraph"},
	{"paragraphs", "short", "Short"},
	{"page", "medium", "Medium"},
	{"pages", "long", "Long"},
}

// DepthHeadings gives the headings in the order of the slider.
func DepthHeadings() []string {
	headings := make([]string, len(levelSpec))
	for i, level := range levelSpec {
		headings[i] = level.Label
	}
	return headings
}

// The five names above are the only headings that publish a depth. The one
// alias here catches a common misspelling; the older, longer names
// ("one sentence", "three paragraphs", "one page", "three pages") do not work.

// depthCount gives how many depths a post can carry.
//
// The table above is the one place that says how many depths there are, and
// this counts them.
func depthCount() int { return len(levelSpec) }

var headAlias = map[string]string{
	"sentance": "sentence",
}

// Level is one depth of one post.
type Level struct {
	Key   string
	Label string
	HTML  template.HTML
	Words int
	Read  string
}

// md turns the markdown of one depth into HTML. Raw HTML is let through,
// because the writer of the posts is the owner of the site.
var md = goldmark.New(
	goldmark.WithExtensions(extension.Typographer, extension.Footnote, extension.Table),
	goldmark.WithRendererOptions(gmhtml.WithUnsafe()),
)

var (
	fenceRe    = regexp.MustCompile("^ {0,3}(`{3,}|~{3,})(.*)$")
	nonWord    = regexp.MustCompile(`[^a-z0-9]+`)
	centerOpen = regexp.MustCompile(`(?i)^:::[ \t]*center[ \t]*$`)
	blockClose = regexp.MustCompile(`^:::[ \t]*$`)
	arrowLine  = regexp.MustCompile(`^->([ \t]|$)`)
)

// fence follows the code fences of a markdown text, line by line. A fence opens
// with three or more of one character, and only a line of that same character,
// at least as long and with nothing after it, closes it. So a long fence can
// hold a shorter one, or one of the other character, as plain text.
type fence struct {
	char   byte
	size   int
	inside bool
}

// next reports whether line is inside a code fence, a fence line included.
func (f *fence) next(line string) bool {
	m := fenceRe.FindStringSubmatch(strings.TrimSuffix(line, "\r"))
	if m == nil {
		return f.inside
	}
	run, rest := m[1], m[2]
	if f.inside {
		if run[0] == f.char && len(run) >= f.size && strings.TrimSpace(rest) == "" {
			f.inside = false
		}
		return true
	}
	if run[0] == '`' && strings.Contains(rest, "`") {
		return false // a backtick run with another backtick after it is code in a line
	}
	f.char, f.size, f.inside = run[0], len(run), true
	return true
}

// isMarker reports whether line is a heading of one #, up to three spaces in.
// Four spaces make it indented code, which is text.
func isMarker(line string) (string, bool) {
	t := strings.TrimLeft(line, " ")
	if len(line)-len(t) > 3 || !strings.HasPrefix(t, "# ") {
		return "", false
	}
	return strings.TrimSpace(strings.TrimPrefix(t, "# ")), true
}

func normalizeHead(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	s = strings.Trim(s, "#*_ ")
	s = nonWord.ReplaceAllString(s, " ")
	s = strings.TrimSpace(s)
	if a, ok := headAlias[s]; ok {
		return a
	}
	return s
}

// expandBlocks turns either of these
//
//	-> one line in the middle
//
//	::: center
//	anything at all
//	:::
//
// into a div around the same markdown. The arrow is a marker at the head of a
// line, the way > marks a quotation, and its block ends at the first line
// without one. The fence wraps a group of blocks at once. A blank line on each side of the two
// html lines is what keeps markdown reading what is between them, so a
// picture, a list or a heading in the middle is still a picture, a list or a
// heading. A block left open at the end of a depth is closed here. Nothing
// inside a code fence is touched.
func expandBlocks(src string) string {
	lines := strings.Split(src, "\n")
	out := make([]string, 0, len(lines)+4)
	var fc fence
	open, arrow := false, false
	for _, line := range lines {
		if fc.next(line) {
			out = append(out, line)
			continue
		}
		t := strings.TrimSpace(line)
		// a run of arrow lines, which ends at the first line without one,
		// the way a quotation ends at a blank line
		if !open {
			if arrowLine.MatchString(t) {
				if !arrow {
					out = append(out, `<div class="center">`, "")
					arrow = true
				}
				out = append(out, strings.TrimSpace(arrowLine.ReplaceAllString(t, "")))
				continue
			}
			if arrow {
				out = append(out, "", "</div>")
				arrow = false
			}
		}
		if !open && centerOpen.MatchString(t) {
			out = append(out, `<div class="center">`, "")
			open = true
			continue
		}
		if open && blockClose.MatchString(t) {
			out = append(out, "", "</div>")
			open = false
			continue
		}
		out = append(out, line)
	}
	if arrow || open {
		out = append(out, "", "</div>")
	}
	return strings.Join(out, "\n")
}

// proseWords counts the words a reader reads, so a picture and its caption do
// not swell the length of a depth. A caption is the italic line under a picture.
func proseWords(src string) int {
	n := 0
	lines := strings.Split(src, "\n")
	for i, line := range lines {
		t := strings.TrimSpace(line)
		if strings.HasPrefix(t, "![") {
			continue
		}
		if strings.HasPrefix(t, ":::") { // a block marker, not a word
			continue
		}
		if arrowLine.MatchString(t) { // the arrow is a marker, the rest is prose
			t = strings.TrimSpace(arrowLine.ReplaceAllString(t, ""))
		}
		if i > 0 && strings.HasPrefix(t, "*") && strings.HasSuffix(t, "*") &&
			strings.HasPrefix(strings.TrimSpace(lines[i-1]), "![") {
			continue
		}
		n += len(strings.Fields(t))
	}
	return n
}

// section holds the raw markdown under one H2.
type section struct {
	head string
	body []string
}

// splitFrontMatter reads the optional key: value block at the top of a file.
func splitFrontMatter(src string) (map[string]string, string) {
	meta := map[string]string{}
	lines := strings.Split(src, "\n")
	if len(lines) == 0 || strings.TrimSpace(lines[0]) != "---" {
		return meta, src
	}
	for i := 1; i < len(lines); i++ {
		if strings.TrimSpace(lines[i]) == "---" {
			return meta, strings.Join(lines[i+1:], "\n")
		}
		if k, v, ok := strings.Cut(lines[i], ":"); ok {
			meta[strings.ToLower(strings.TrimSpace(k))] = strings.TrimSpace(v)
		}
	}
	// A block that is never closed is not front matter at all. Without this,
	// every "key: value" line in the whole file would be read as a setting,
	// and a line of prose could hide the post.
	return map[string]string{}, src
}

// colorNames are the accents a post may ask for by name. The words are the
// ones Tailwind uses, because they are easy to remember; the values are in
// static/style.css and are this site's own.
var colorNames = map[string]bool{
	"slate":   true,
	"gray":    true,
	"zinc":    true,
	"neutral": true,
	"stone":   true,
	"red":     true,
	"orange":  true,
	"amber":   true,
	"yellow":  true,
	"lime":    true,
	"green":   true,
	"emerald": true,
	"teal":    true,
	"cyan":    true,
	"sky":     true,
	"blue":    true,
	"indigo":  true,
	"violet":  true,
	"purple":  true,
	"fuchsia": true,
	"pink":    true,
	"rose":    true,
}

// ColorNames lists the accents a post can use, in alphabetical order.
func ColorNames() []string {
	return slices.Sorted(maps.Keys(colorNames))
}

// colorName reads the color line of the front matter. A name that is not one
// of the known ones is dropped, so a typo leaves the page as it was instead of
// giving it no accent at all.
func colorName(v string) string {
	name := strings.ToLower(strings.TrimSpace(v))
	if colorNames[name] {
		return name
	}
	return ""
}

// depthName reads the depth line of the front matter: the name a post opens
// at. It takes the same words the headings take, so "short" and "Short" and
// the "sentance" misspelling all work. A name that is not one of the five is
// dropped, and the post opens the way every other post does.
func depthName(v string) string {
	name := normalizeHead(v)
	for _, spec := range levelSpec {
		if name == spec.Head {
			return spec.Head
		}
	}
	return ""
}

// truthy reads a front matter flag. A key that is absent, empty or anything
// else is false, so a half-written line never publishes by mistake.
func truthy(v string) bool {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "true", "yes", "on", "1":
		return true
	}
	return false
}

// parsePost reads one markdown file from a source and cuts it into depth
// levels. The path is the one the source gave, so a file on disk and a file
// inside the program are read the same way.
func parsePost(src content.Source, file string) (*Post, error) {
	raw, err := src.Read(file)
	if err != nil {
		return nil, err
	}
	meta, body := splitFrontMatter(string(raw))

	p := &Post{
		Slug:   strings.TrimSuffix(path.Base(file), path.Ext(file)),
		Tag:    meta["tag"],
		Image:  meta["image"],
		File:   file,
		Draft:  truthy(meta["draft"]),
		Pinned: truthy(meta["pinned"]),
		Color:  colorName(meta["color"]),
		Depth:  depthName(meta["depth"]),
	}
	if value := meta["order"]; p.Pinned && value != "" {
		if order, err := strconv.Atoi(value); err == nil {
			p.Order = order
			p.HasOrder = true
		} else {
			p.BadOrder = value
		}
	}
	if d, ok := meta["date"]; ok {
		t, err := time.Parse("2006-01-02", d)
		if err != nil {
			// the date is there and cannot be read: the file time stands in
			// for it, and the check names the date that was written
			p.BadDate = d
			p.DateBroken = true
		} else {
			p.Date = t
			p.DateWritten = true
		}
	}
	if !p.DateWritten {
		if fi, err := src.Stat(file); err == nil {
			p.Date = fi.ModTime()
		}
	}

	var secs []section
	var cur *section
	var fc fence
	for _, line := range strings.Split(body, "\n") {
		if !fc.next(line) {
			// Every heading of one # is a marker: the first one is the title,
			// and each one after it names a depth. A heading of two # or more
			// is ordinary text inside the depth it sits in.
			if name, ok := isMarker(line); ok {
				if p.Title == "" {
					p.Title = name
					continue
				}
				secs = append(secs, section{head: normalizeHead(name)})
				cur = &secs[len(secs)-1]
				continue
			}
		}
		if cur != nil {
			cur.body = append(cur.body, line)
		}
	}
	if p.Title == "" {
		p.Title = p.Slug
	}

	// A depth written twice keeps both: the sections join in file order, with
	// a blank line between, so nothing the writer wrote is dropped. The check
	// names the depth, so the writer can merge the two by hand.
	found := map[string]string{}
	seen := map[string]int{}
	for _, s := range secs {
		body := strings.Join(s.body, "\n")
		if seen[s.head] > 0 {
			found[s.head] += "\n\n" + body
		} else {
			found[s.head] = body
		}
		seen[s.head]++
	}
	for _, spec := range levelSpec {
		if seen[spec.Head] > 1 {
			p.Duplicates = append(p.Duplicates, spec.Label)
		}
	}

	for _, spec := range levelSpec {
		text, ok := found[spec.Head]
		if !ok || strings.TrimSpace(text) == "" {
			p.Missing = append(p.Missing, spec.Label)
			continue
		}
		var buf bytes.Buffer
		if err := md.Convert([]byte(expandBlocks(text)), &buf); err != nil {
			return nil, fmt.Errorf("%s: %w", file, err)
		}
		words := proseWords(text)
		p.Levels = append(p.Levels, Level{
			Key:   spec.Key,
			Label: spec.Label,
			HTML:  template.HTML(buf.String()),
			Words: words,
			Read:  readingTime(words),
		})
	}
	p.Published = len(p.Levels) > 0
	return p, nil
}
