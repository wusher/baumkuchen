package blog

import (
	"bytes"
	"encoding/xml"
	"html"
	"net/url"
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

func (s *Site) feed() ([]byte, error) {
	if s.origin == "" {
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
			raw := strings.TrimSpace(html.UnescapeString(string(value)))
			if strings.HasPrefix(raw, "/") && !strings.HasPrefix(raw, "//") {
				raw = s.origin + s.base + raw
			}
			link, err := address.Parse(raw)
			if err != nil {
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
// A comma inside a URL (as in a data URL) belongs to it.
func rewriteSrcset(value []byte, rewrite func([]byte) []byte) []byte {
	var out bytes.Buffer
	for i := 0; i < len(value); {
		if isSpace(value[i]) || value[i] == ',' {
			out.WriteByte(value[i])
			i++
			continue
		}
		start := i
		for i < len(value) && !isSpace(value[i]) {
			i++
		}
		url := bytes.TrimRight(value[start:i], ",")
		out.Write(rewrite(url))
		if end := start + len(url); end < i {
			out.Write(value[end:i])
			continue
		}
		// Copy the descriptor up to the next candidate.
		for i < len(value) && value[i] != ',' {
			out.WriteByte(value[i])
			i++
		}
	}
	return out.Bytes()
}
