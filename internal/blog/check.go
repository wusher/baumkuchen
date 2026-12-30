package blog

import (
	"fmt"
	"html"
	"io/fs"
	"net/url"
	"regexp"
	"strings"
)

// SchemaVersion is the shape of the report the check command gives.
//
// It is written down first, so that a script can read it before it reads
// anything else and knows what it is looking at. It changes when the shape
// changes, and for nothing else.
const SchemaVersion = 1

// The levels a finding can have.
const (
	// LevelError is a finding that stops the writing from being right.
	LevelError = "error"
	// LevelWarning is a finding the writer should know about, and that does
	// not stop the site.
	LevelWarning = "warning"
)

// The kinds of thing a finding can be about.
const (
	// KindMissingDepths is a post that does not carry every depth.
	KindMissingDepths = "missing-depths"
	// KindDuplicateDepth is a depth the file writes under more than one heading.
	KindDuplicateDepth = "duplicate-depth"
	// KindBadDate is a date that cannot be read.
	KindBadDate = "bad-date"
	// KindDuplicateSlug is two files that want the same address.
	KindDuplicateSlug = "duplicate-slug"
	// KindMissingPicture is a picture a post points at that is not there.
	KindMissingPicture = "missing-picture"
	// KindBadImage is an image line that cannot name a share picture.
	KindBadImage = "bad-image"
)

// Finding is one thing the check command reports.
type Finding struct {
	// Level is "error" or "warning".
	Level string `json:"level"`
	// Kind names the sort of thing it is, so a script can pick it out.
	Kind string `json:"kind"`
	// Slug is the post it is about, when it is about one.
	Slug string `json:"slug,omitempty"`
	// File is the file it is about, when it is about one.
	File string `json:"file,omitempty"`
	// Message says what is wrong, in a sentence.
	Message string `json:"message"`
}

// Report is what the check command gives: the counts of the site, and
// everything it found wrong with it.
type Report struct {
	// Schema is the shape of the report. It is the first field, so a script
	// reads it before anything else.
	Schema int `json:"schema"`
	// Published is the number of posts that carry a depth and are not drafts.
	Published int `json:"published"`
	// Drafts is the number of posts held back.
	Drafts int `json:"drafts"`
	// Incomplete is the number of files that carry no depth at all.
	Incomplete int `json:"incomplete"`
	// Warnings and Errors count the findings.
	Warnings int `json:"warnings"`
	Errors   int `json:"errors"`
	// Findings is every one of them, in the order they were found.
	Findings []Finding `json:"findings"`
}

// Check reads the posts and says what is wrong with them.
//
// The same report is given as text and as JSON: the JSON holds every finding
// the text names, and the same counts.
func (s *Site) Check() Report {
	report := Report{
		Schema:     SchemaVersion,
		Published:  len(s.store.Published()),
		Drafts:     len(s.store.Drafts()),
		Incomplete: len(s.store.Incomplete()),
		Findings:   []Finding{},
	}
	for _, p := range s.store.Index() {
		report.Findings = append(report.Findings, s.depthFindings(p)...)
	}
	for _, p := range s.store.Incomplete() {
		report.Findings = append(report.Findings, s.depthFindings(p)...)
	}
	for _, p := range s.store.Index() {
		report.Findings = append(report.Findings, s.duplicateFindings(p)...)
	}
	for _, p := range s.store.Incomplete() {
		report.Findings = append(report.Findings, s.duplicateFindings(p)...)
	}
	for _, p := range s.store.Index() {
		report.Findings = append(report.Findings, s.dateFindings(p)...)
	}
	// a file with no depth is not in the index, but its date is still written
	for _, p := range s.store.Incomplete() {
		report.Findings = append(report.Findings, s.dateFindings(p)...)
	}
	for _, d := range s.store.Duplicates() {
		report.add(Finding{
			Level:   LevelError,
			Kind:    KindDuplicateSlug,
			Slug:    d.Slug,
			File:    d.Second,
			Message: fmt.Sprintf("two files want /post/%s: %s and %s", d.Slug, d.First, d.Second),
		})
	}
	report.Findings = append(report.Findings, s.pictureFindings()...)
	for _, f := range report.Findings {
		switch f.Level {
		case LevelError:
			report.Errors++
		default:
			report.Warnings++
		}
	}
	return report
}

// add puts a finding on the report.
func (r *Report) add(f Finding) {
	r.Findings = append(r.Findings, f)
}

// depthFindings says what a post is missing.
//
// A post that carries no depth at all cannot publish: that is an error,
// unless it is a draft, which is a file being written and not a file gone
// wrong. A post that carries some of the depths may stop early by design, so
// that is a warning.
func (s *Site) depthFindings(p *Post) []Finding {
	if len(p.Missing) == 0 {
		return nil
	}
	if len(p.Missing) == depthCount() {
		if p.Draft {
			return []Finding{{
				Level:   LevelWarning,
				Kind:    KindMissingDepths,
				Slug:    p.Slug,
				File:    p.File,
				Message: "no depth yet: it is a draft, so nothing is written under the headings",
			}}
		}
		return []Finding{{
			Level:   LevelError,
			Kind:    KindMissingDepths,
			Slug:    p.Slug,
			File:    p.File,
			Message: "no depth at all: this file cannot publish",
		}}
	}
	return []Finding{{
		Level:   LevelWarning,
		Kind:    KindMissingDepths,
		Slug:    p.Slug,
		File:    p.File,
		Message: "no depth for: " + strings.Join(p.Missing, ", "),
	}}
}

// duplicateFindings names each depth a file writes more than once.
//
// The text of both sections is kept and shown, joined in file order, so this
// is a warning: the writer decides whether the two belong together.
func (s *Site) duplicateFindings(p *Post) []Finding {
	var out []Finding
	for _, label := range p.Duplicates {
		out = append(out, Finding{
			Level:   LevelWarning,
			Kind:    KindDuplicateDepth,
			Slug:    p.Slug,
			File:    p.File,
			Message: fmt.Sprintf("%s: the depth %q is written more than once: the sections are joined in file order", p.File, label),
		})
	}
	return out
}

// dateFindings says what is wrong with the date of a post.
func (s *Site) dateFindings(p *Post) []Finding {
	if !p.DateBroken {
		return nil
	}
	if p.BadDate == "" {
		return []Finding{{
			Level:   LevelError,
			Kind:    KindBadDate,
			Slug:    p.Slug,
			File:    p.File,
			Message: "the date is blank: it wants a day, as in 2026-01-31",
		}}
	}
	return []Finding{{
		Level:   LevelError,
		Kind:    KindBadDate,
		Slug:    p.Slug,
		File:    p.File,
		Message: fmt.Sprintf("the date %q cannot be read: it wants a day, as in 2026-01-31", p.BadDate),
	}}
}

// markupComment, markupTag and markupAttr read the markup a post was rendered to.
var (
	markupComment = regexp.MustCompile(`(?s)<!--.*?-->`)
	markupTag     = regexp.MustCompile(`<[a-zA-Z][^\s/>]*(?:"[^"]*"|'[^']*'|[^'">])*>`)
	markupAttr    = regexp.MustCompile(`([a-zA-Z_:][-\w:.]*)\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s"'>]+))`)
)

// pictureAttrs are the attributes of a tag that name a file to load.
var pictureAttrs = map[string]bool{
	"src": true, "srcset": true, "href": true, "poster": true, "data-src": true,
}

// mediaRefs finds the pictures a page points at.
//
// It reads the attributes of the tags of the page, not its text: the words of
// a post, and the code in it, may write /media/ without pointing at anything.
// The address must begin with /media/: a picture on another host is not ours
// to look for, and the writing does not point at our images folder. The
// escapes of the markup are read back before the address is judged.
func mediaRefs(h string) []string {
	var out []string
	h = markupComment.ReplaceAllString(h, "")
	for _, tag := range markupTag.FindAllString(h, -1) {
		for _, m := range markupAttr.FindAllStringSubmatch(tag, -1) {
			name := strings.ToLower(m[1])
			if !pictureAttrs[name] {
				continue
			}
			value := m[2] + m[3] + m[4]
			value = html.UnescapeString(value)
			candidates := []string{value}
			if name == "srcset" {
				candidates = nil
				for _, c := range strings.Split(value, ",") {
					if f := strings.Fields(c); len(f) > 0 {
						candidates = append(candidates, f[0])
					}
				}
			}
			for _, c := range candidates {
				if rest, ok := strings.CutPrefix(strings.TrimSpace(c), "/media/"); ok && rest != "" {
					out = append(out, rest)
				}
			}
		}
	}
	return out
}

// pictureName gives the name of the picture, as the file is named on disk.
//
// A path may end in #left, #right or #center, which says where the picture
// sits on the page. It is not part of the name of the file. A query after the
// name asks for the same picture again, and says nothing about the file. The
// escapes of a URL are read back, so a picture whose name holds a space is
// looked for under the name it has on disk.
func pictureName(path string) string {
	name, _, _ := strings.Cut(path, "#")
	name, _, _ = strings.Cut(name, "?")
	if unescaped, err := url.PathUnescape(name); err == nil {
		return unescaped
	}
	return name
}

// pictureFindings says which pictures the posts point at that are not there.
//
// One picture is reported once for a post, however many depths point at it:
// the writing is wrong in one place, however many times it shows.
func (s *Site) pictureFindings() []Finding {
	var out []Finding
	seen := map[string]bool{}
	checkImage := func(name string, p *Post) {
		if name == "" {
			return
		}
		f := Finding{Level: LevelError}
		if p != nil {
			f.File, f.Slug = p.File, p.Slug
			seen[p.Slug+"\x00"+name] = true
		}
		if !shareImageName(name) {
			f.Kind = KindBadImage
			f.Message = fmt.Sprintf("image: %q must name a PNG, JPEG, GIF or WebP in the images folder", name)
		} else if !s.hasImage(name) {
			f.Kind = KindMissingPicture
			f.Message = fmt.Sprintf("image: %s is not in the images folder", name)
		} else if !s.decodableImage(name) {
			f.Kind = KindBadImage
			f.Message = fmt.Sprintf("image: %s is not a PNG, JPEG, GIF or WebP picture", name)
		} else {
			return
		}
		if p == nil {
			f.Message = "site " + f.Message
		}
		out = append(out, f)
	}
	checkImage(s.image, nil)
	for _, p := range s.store.Incomplete() {
		checkImage(p.Image, p)
	}
	for _, p := range s.store.Index() {
		checkImage(p.Image, p)
		for _, level := range p.Levels {
			for _, ref := range mediaRefs(string(level.HTML)) {
				name := pictureName(ref)
				key := p.Slug + "\x00" + name
				if seen[key] {
					continue
				}
				seen[key] = true
				if f := s.pictureFinding(p, name); f != nil {
					out = append(out, *f)
				}
			}
		}
	}
	return out
}

// pictureFinding says what is wrong with one picture, if anything.
//
// It gives nothing back when the picture is there.
func (s *Site) pictureFinding(p *Post, name string) *Finding {
	if _, err := fs.Stat(s.media, name); err == nil {
		return nil
	}
	return &Finding{
		Level:   LevelError,
		Kind:    KindMissingPicture,
		Slug:    p.Slug,
		File:    p.File,
		Message: fmt.Sprintf("the picture %s is not in the images folder", name),
	}
}
