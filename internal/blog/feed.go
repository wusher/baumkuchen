package blog

import (
	"bytes"
	"encoding/xml"
	"html"
	"net/url"
	"regexp"
	"strings"
	"time"
)

type atomFeed struct {
	XMLName xml.Name    `xml:"http://www.w3.org/2005/Atom feed"`
	Lang    string      `xml:"xml:lang,attr"`
	ID      string      `xml:"id"`
	Title   string      `xml:"title"`
	Updated time.Time   `xml:"updated"`
	Author  string      `xml:"author>name"`
	Links   []atomLink  `xml:"link"`
	Entries []atomEntry `xml:"entry"`
}

type atomLink struct {
	Rel  string `xml:"rel,attr"`
	Href string `xml:"href,attr"`
}

type atomEntry struct {
	ID      string      `xml:"id"`
	Title   string      `xml:"title"`
	Updated time.Time   `xml:"updated"`
	Link    atomLink    `xml:"link"`
	Summary string      `xml:"summary"`
	Content atomContent `xml:"content"`
}

type atomContent struct {
	Type string `xml:"type,attr"`
	HTML string `xml:",chardata"`
}

var urlWhitespace = strings.NewReplacer("\t", "", "\r", "", "\n", "")
var urlScheme = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9+.-]*:`)
var urlPercent = regexp.MustCompile(`%[[:xdigit:]]{2}|%`)

// Keep existing escapes when a filename also contains a literal percent.
func escapeLiteralPercents(raw string) string {
	return urlPercent.ReplaceAllStringFunc(raw, func(match string) string {
		if match == "%" {
			return "%25"
		}
		return match
	})
}

func (s *Site) feed() ([]byte, error) {
	if FeedOff(s.origin) != "" {
		return nil, nil
	}
	feed := atomFeed{
		Lang: s.lang, ID: s.AbsoluteURL("/"), Title: s.title, Author: s.author,
		Links: []atomLink{{"self", s.AbsoluteURL("/feed.xml")}, {"alternate", s.AbsoluteURL("/")}},
		// Even an empty feed needs a date. Keep it the same on every build.
		Updated: time.Unix(0, 0).UTC(),
	}
	if feed.Author == "" {
		feed.Author = s.title
	}
	_, posts := splitPinned(s.store.Published())
	if len(posts) > 0 {
		feed.Updated = posts[0].Date.UTC()
	}
	for _, p := range posts[:min(20, len(posts))] {
		id := s.AbsoluteURL(PostPath(p.Slug))
		address, err := url.Parse(id)
		if err != nil {
			return nil, err
		}
		longest := p.Levels[len(p.Levels)-1]
		absolute := func(value []byte) []byte {
			raw := strings.TrimSpace(unescapeAttribute(value))
			// Browsers discard tabs and line breaks even between two slashes.
			raw = urlWhitespace.Replace(raw)
			// Only relative URLs and special schemes treat backslashes as slashes.
			switch strings.ToLower(urlScheme.FindString(raw)) {
			case "", "http:", "https:", "ws:", "wss:", "ftp:", "file:":
			default:
				return value
			}
			end := strings.IndexAny(raw, "?#")
			if end < 0 {
				end = len(raw)
			}
			path := strings.ReplaceAll(raw[:end], `\`, "/")
			// net/url needs exactly two slashes before the host.
			if strings.HasPrefix(path, "///") {
				path = "//" + strings.TrimLeft(path, "/")
			}
			raw = path + raw[end:]
			localRoot := strings.HasPrefix(raw, "/") && !strings.HasPrefix(raw, "//")
			if localRoot {
				raw = s.origin + s.base + raw
			}
			link, err := address.Parse(raw)
			if err != nil && strings.Contains(raw, "%") {
				raw = escapeLiteralPercents(raw)
				link, err = address.Parse(raw)
			}
			if err != nil {
				if localRoot {
					return []byte(html.EscapeString(raw))
				}
				return value
			}
			return []byte(html.EscapeString(link.String()))
		}
		body := rewriteLinks([]byte(longest.HTML), s.links == LinksSlash, func(attr string, value []byte) []byte {
			if attr == "srcset" {
				return rewriteSrcset(value, absolute)
			}
			if pictureAttrs[attr] {
				return absolute(value)
			}
			return value
		})
		feed.Entries = append(feed.Entries, atomEntry{
			ID: id, Title: p.Title, Updated: p.Date.UTC(), Link: atomLink{"alternate", id},
			Summary: plainText(p.Lead()), Content: atomContent{"html", string(body)},
		})
	}
	body, err := xml.MarshalIndent(feed, "", "  ")
	if err != nil {
		return nil, err
	}
	return append([]byte(xml.Header), body...), nil
}

// rewriteSrcset keeps the spacing and descriptors of each candidate.
func rewriteSrcset(value []byte, rewrite func([]byte) []byte) []byte {
	var out bytes.Buffer
	copied := 0
	forEachSrcsetURL(value, func(start, end int) {
		out.Write(value[copied:start])
		out.Write(rewrite(value[start:end]))
		copied = end
	})
	out.Write(value[copied:])
	return out.Bytes()
}

// forEachSrcsetURL visits the URL of each candidate in the raw attribute.
// A comma inside a URL (as in a data URL) belongs to it.
func forEachSrcsetURL(value []byte, visit func(start, end int)) {
	for i := 0; i < len(value); {
		c, width := attributeByte(value[i:])
		if isSpace(c) || c == ',' {
			i += width
			continue
		}
		start, end := i, i
		for i < len(value) {
			c, width = attributeByte(value[i:])
			if isSpace(c) {
				break
			}
			i += width
			if c != ',' {
				end = i
			}
		}
		visit(start, end)
		if end < i {
			continue // a trailing comma ended this candidate
		}
		// Skip the descriptor up to the next candidate.
		for i < len(value) {
			c, width = attributeByte(value[i:])
			i += width
			if c == ',' {
				break
			}
		}
	}
}
