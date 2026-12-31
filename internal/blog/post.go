// A post that is already built, and the questions a template asks of it.
package blog

import (
	"fmt"
	"html"
	"html/template"
	"regexp"
	"strings"
	"time"
	"unicode"
)

// readingTime turns a word count into "0.2 min" or "8.8 min", at the usual
// reading speed for prose of about 165 words a minute.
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
	Image     string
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
	// Order puts lower numbers first among pinned pages.
	Order int
	// HasOrder keeps an order of zero apart from a missing or unreadable order.
	HasOrder bool
	// BadOrder holds the value the check warns about on a pinned page.
	BadOrder string
	// Color names the accent this page takes, from the list in parse.go. An
	// empty one leaves the site's own accent in place.
	Color string
	// Depth is the one this post opens at, by its name in the markdown. It
	// beats the depth the reader last chose, and the address beats it.
	Depth string
	// DateWritten is true when Date came from a readable front matter date.
	DateWritten bool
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

func (p *Post) DateText() string {
	if p.Date.IsZero() {
		return ""
	}
	// the short month: "20 Aug 2026", which the page then sets in lower case
	return p.Date.Format("2 Jan 2006")
}

var (
	// footnoteRefRe matches the raised number a footnote reference leaves in
	// the text, and footnoteListRe the list of notes at the foot of a depth.
	footnoteRefRe  = regexp.MustCompile(`(?s)<sup[^>]*id="fnref[^"]*"[^>]*>.*?</sup>`)
	footnoteListRe = regexp.MustCompile(`(?s)<div[^>]*class="footnotes"[^>]*>.*</div>`)
	// blockTagRe matches the tags that separate one run of text from the next.
	blockTagRe = regexp.MustCompile(`(?i)</?(p|div|li|ul|ol|br|hr|h[1-6]|blockquote|pre|table|tr|td|th)\b[^>]*>`)
	tagRe      = regexp.MustCompile(`<[^>]*>`)
)

// abbreviations are the known words (lower case, without their stop) after
// which a stop does not end a sentence. Initials such as "J." and dotted forms
// such as "U.S." or "e.g." are recognised by their shape, not listed here.
var abbreviations = map[string]bool{
	// titles
	"mr": true, "mrs": true, "ms": true, "dr": true, "prof": true, "sr": true,
	"jr": true, "st": true, "mt": true, "rev": true, "hon": true, "gen": true,
	"col": true, "capt": true, "lt": true, "sgt": true, "gov": true, "sen": true,
	"rep": true, "pres": true,
	// common words
	"vs": true, "etc": true, "approx": true, "est": true, "fig": true,
	"no": true, "vol": true, "ed": true, "eds": true, "al": true, "cf": true,
	"inc": true, "ltd": true, "co": true, "corp": true, "dept": true,
	// months
	"jan": true, "feb": true, "mar": true, "apr": true, "jun": true, "jul": true,
	"aug": true, "sep": true, "sept": true, "oct": true, "nov": true, "dec": true,
}

// isAbbreviation reports whether the word that ends at a stop is an
// abbreviation, an initial or a dotted form, so the stop is not a sentence end.
func isAbbreviation(word string) bool {
	word = strings.ToLower(strings.TrimLeft(word, "\"'(["))
	if strings.Contains(word, ".") || abbreviations[word] {
		return true
	}
	r := []rune(word)
	return len(r) == 1 && unicode.IsLetter(r[0])
}

// sentenceEnd finds a possible end of a sentence: a stop, then a space.
var sentenceEnd = regexp.MustCompile(`[.!?]["')\]]*(\s|$)`)

// plainText turns the HTML of a depth into one line of plain text. Footnote
// references and notes are dropped first; a block tag becomes a space, but an
// inline tag leaves nothing, so "<b>twice</b>." stays "twice.".
func plainText(h template.HTML) string {
	s := footnoteRefRe.ReplaceAllString(string(withoutPictures(h)), "")
	s = footnoteListRe.ReplaceAllString(s, "")
	s = blockTagRe.ReplaceAllString(s, " ")
	s = html.UnescapeString(tagRe.ReplaceAllString(s, ""))
	return strings.Join(strings.Fields(s), " ")
}

// firstSentence cuts text after its first sentence: the first stop, then a
// space, that does not follow an abbreviation. Text with none is kept whole.
func firstSentence(s string) string {
	for _, loc := range sentenceEnd.FindAllStringSubmatchIndex(s, -1) {
		before := s[:loc[0]]
		if s[loc[0]] == '.' {
			word := before[strings.LastIndexByte(before, ' ')+1:]
			if isAbbreviation(word) {
				continue
			}
		}
		return strings.TrimSpace(s[:loc[2]])
	}
	return strings.TrimSpace(s)
}

// Description gives the text for the description meta tag of the post's page:
// its Sentence depth as plain text, or the first sentence of its shortest
// depth. A post with no text gives "".
func (p *Post) Description() string {
	for _, l := range p.Levels {
		if l.Key == "sentence" {
			if s := plainText(l.HTML); s != "" {
				return s
			}
		}
	}
	for _, l := range p.Levels {
		s := plainText(firstBlock(withoutPictures(l.HTML)))
		if s == "" {
			continue
		}
		return firstSentence(s)
	}
	return ""
}
