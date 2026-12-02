// A post that is already built, and the questions a template asks of it.
package blog

import (
	"fmt"
	"html"
	"html/template"
	"regexp"
	"strings"
	"time"
)

func readingTime(words int) string {
	const perMinute = 165.0
	return fmt.Sprintf("%.1f min", float64(words)/perMinute)
}

// cardTime is readingTime for the index, where a rounded zero shows as "<1",
// because a card should not promise that a post takes no time at all.

func cardTime(words int) string {
	t := readingTime(words)
	if strings.HasPrefix(t, "0.0 ") {
		return "<1 min"
	}
	return t
}

// Post is one markdown file from the posts folder.

type Post struct {
	Slug      string
	Title     string
	Date      time.Time
	Tag       string
	Levels    []Level
	Published bool
	Missing   []string
	// Duplicates names the depths the file writes under more than one heading.
	// Their text is joined in file order, not dropped.
	Duplicates []string
	File       string

	// Draft keeps a post off the built site. It is still on the index and
	// still readable while the server runs, with a mark, so a writer sees it
	// as a reader would.
	Draft bool
	// Pinned holds a page at the top of the index and takes its furniture
	// away: no tag, no date, no depth count. It is a page, not a post.
	Pinned bool
	// Color names the accent this page takes, from the list in parse.go. An
	// empty one leaves the site's own accent in place.
	Color string
	// Depth is the one this post opens at, by its name in the markdown. It
	// beats the depth the reader last chose, and the address beats it.
	Depth string
	// BadDate is the date in the front matter that could not be read. It is
	// empty when there was no date, when the date line was blank, or when the
	// one there was read: DateBroken tells those apart.
	BadDate string
	// DateBroken is true when the front matter has a date line that could not
	// be read, a blank one included. A post with no date line at all leaves it
	// false, and takes the time of its file.
	DateBroken bool
}

// Lead gives the one sentence version. A post that does not carry that depth
// gives the shortest depth it has. A picture never reaches the card: the card
// is a line of prose, and a full picture would swallow the index.

func (p *Post) Lead() template.HTML {
	for _, l := range p.Levels {
		if l.Key == "sentence" {
			return withoutPictures(l.HTML)
		}
	}
	if len(p.Levels) > 0 {
		return firstBlock(withoutPictures(p.Levels[0].HTML))
	}
	return ""
}

var firstPara = regexp.MustCompile(`(?s)<p>.*?</p>`)

// withoutPictures drops every paragraph that holds a picture. The picture and
// its caption share one paragraph, so the caption goes with it.

func withoutPictures(h template.HTML) template.HTML {
	s := firstPara.ReplaceAllStringFunc(string(h), func(p string) string {
		if strings.Contains(p, "<img") {
			return ""
		}
		return p
	})
	return template.HTML(strings.TrimSpace(s))
}

// firstBlock keeps the opening paragraph only, so a card stays a card when the
// shortest depth a post carries is a long one.

func firstBlock(h template.HTML) template.HTML {
	if m := firstPara.FindString(string(h)); m != "" {
		return template.HTML(m)
	}
	return h
}

// Read gives the reading time of the whole post.

func (p *Post) Read() string { return cardTime(p.Words()) }

// WordRange gives the shortest and the longest depth, as "46–1446".

func (p *Post) WordRange() string {
	lo, hi := p.span()
	if lo == hi {
		return fmt.Sprintf("%d", hi)
	}
	return fmt.Sprintf("%d–%d", lo, hi)
}

// ReadRange gives the reading time of those two depths, as "<1–7 min".

func (p *Post) ReadRange() string {
	lo, hi := p.span()
	short, long := cardTime(lo), cardTime(hi)
	if short == long {
		return long
	}
	return strings.TrimSuffix(short, " min") + "–" + long
}

// span gives the word count of the shortest and of the longest depth.

func (p *Post) span() (int, int) {
	if len(p.Levels) == 0 {
		return 0, 0
	}
	lo, hi := p.Levels[0].Words, p.Levels[0].Words
	for _, l := range p.Levels[1:] {
		if l.Words < lo {
			lo = l.Words
		}
		if l.Words > hi {
			hi = l.Words
		}
	}
	return lo, hi
}

// Words gives the word count of the deepest level.

func (p *Post) Words() int {
	n := 0
	for _, l := range p.Levels {
		n += l.Words
	}
	return n
}

func (p *Post) DateText() string {
	if p.Date.IsZero() {
		return ""
	}
	// the short month: "20 Aug 2026", which the page then sets in lower case
	return p.Date.Format("2 Jan 2006")
}

var tagRe = regexp.MustCompile(`<[^>]*>`)

// sentenceEnd finds the end of the first sentence: a stop, then a space.
var sentenceEnd = regexp.MustCompile(`[.!?]["')\]]*(\s|$)`)

// Description gives the text for the description meta tag of the post's page:
// its Sentence depth as plain text, or the first sentence of its shortest
// depth. A post with no text gives "".
func (p *Post) Description() string {
	plain := func(h template.HTML) string {
		s := html.UnescapeString(tagRe.ReplaceAllString(string(withoutPictures(h)), " "))
		return strings.Join(strings.Fields(s), " ")
	}
	for _, l := range p.Levels {
		if l.Key == "sentence" {
			if s := plain(l.HTML); s != "" {
				return s
			}
		}
	}
	for _, l := range p.Levels {
		s := plain(firstBlock(withoutPictures(l.HTML)))
		if s == "" {
			continue
		}
		if loc := sentenceEnd.FindStringSubmatchIndex(s); loc != nil {
			s = s[:loc[2]]
		}
		return strings.TrimSpace(s)
	}
	return ""
}
