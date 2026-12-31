package blog

import (
	"encoding/xml"
	"fmt"
	"time"
)

type sitemapSet struct {
	XMLName xml.Name     `xml:"http://www.sitemaps.org/schemas/sitemap/0.9 urlset"`
	URLs    []sitemapURL `xml:"url"`
}

type sitemapURL struct {
	Loc     string `xml:"loc"`
	LastMod string `xml:"lastmod,omitempty"`
}

type sitemapPages struct {
	posts []*Post
	tags  []string
}

// sitemapPages also lets robots.txt check the limit without encoding the XML.
func (s *Site) sitemapPages() (*sitemapPages, error) {
	if SitemapOff(s.origin, s.blockRobots) != "" {
		return nil, nil
	}
	posts := s.store.Published()
	tags := exportTags(posts, nil)
	if n := 1 + len(posts) + len(tags); n > 50000 {
		return nil, fmt.Errorf("sitemap.xml has %d addresses, the limit is 50000", n)
	}
	return &sitemapPages{posts: posts, tags: tags}, nil
}

func (s *Site) sitemap() ([]byte, error) {
	pages, err := s.sitemapPages()
	if err != nil || pages == nil {
		return nil, err
	}
	set := sitemapSet{URLs: []sitemapURL{{Loc: s.AbsoluteURL("/")}}}
	for _, p := range pages.posts {
		u := sitemapURL{Loc: s.AbsoluteURL(PostPath(p.Slug))}
		if p.DateWritten {
			u.LastMod = p.Date.Format(time.DateOnly)
		}
		set.URLs = append(set.URLs, u)
	}
	for _, tag := range pages.tags {
		set.URLs = append(set.URLs, sitemapURL{Loc: s.AbsoluteURL(TagPath(tag))})
	}
	body, err := xml.MarshalIndent(set, "", "  ")
	if err != nil {
		return nil, err
	}
	return append([]byte(xml.Header), body...), nil
}
