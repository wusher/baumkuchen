package blog

import (
	"encoding/json"
	"html/template"
	"strings"
)

type structuredPage struct {
	Context          string            `json:"@context"`
	Type             string            `json:"@type"`
	Name             string            `json:"name,omitempty"`
	Headline         string            `json:"headline,omitempty"`
	Description      string            `json:"description"`
	URL              string            `json:"url"`
	MainEntityOfPage string            `json:"mainEntityOfPage,omitempty"`
	InLanguage       string            `json:"inLanguage"`
	DatePublished    string            `json:"datePublished,omitempty"`
	Author           *structuredAuthor `json:"author,omitempty"`
}

type structuredAuthor struct {
	Type string `json:"@type"`
	Name string `json:"name"`
}

func (d *pageData) structuredData(name string) (template.JS, error) {
	if d.Canonical == "" {
		return "", nil
	}
	page := structuredPage{
		Context:     "https://schema.org",
		Description: d.Description,
		URL:         d.Canonical,
		InLanguage:  d.Lang,
	}
	switch {
	case name == "index.html" && d.TagName == "":
		page.Type = "WebSite"
		page.Name = d.Site
	case name == "post.html" && d.Post != nil && !d.Post.Pinned:
		page.Type = "BlogPosting"
		page.Headline = d.Title
		page.MainEntityOfPage = d.Canonical
		if d.Post.DateWritten {
			page.DatePublished = d.Post.Date.Format("2006-01-02")
		}
		if d.Author != "" {
			page.Author = &structuredAuthor{Type: "Person", Name: d.Author}
		}
	default:
		return "", nil
	}

	// Escape HTML so even a title containing </script> stays inside the script.
	var buf strings.Builder
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(true)
	if err := enc.Encode(page); err != nil {
		return "", err
	}
	return template.JS(buf.String()), nil
}
