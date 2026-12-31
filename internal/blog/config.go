// The settings file: the few things that change from site to site, and from
// one machine to the next.
package blog

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

// File is what baumkuchen.yml holds. Every field has a working default, so a
// site with no settings file still runs.
type File struct {
	// Title is the name of the site, in the tab and beside every page name.
	Title string `yaml:"title"`
	// Lang is the BCP 47 language tag for every page.
	Lang string `yaml:"lang"`
	// Author is the name in the author meta tag. Empty hides it.
	Author string `yaml:"author"`
	// Heading is the homepage h1. Empty hides it.
	Heading string `yaml:"heading"`
	// Description is the text of the description meta tag on the index and on
	// every page that has none of its own. Empty means the default.
	Description string `yaml:"description"`
	// Image names the picture in images/ to share with a link.
	Image string `yaml:"image"`
	// Favicon overrides favicon.svg in the posts folder with a local file.
	Favicon string `yaml:"favicon"`
	// Posts is the folder the markdown is read from.
	Posts string `yaml:"posts"`
	// Dist is the folder the built site is written to.
	Dist string `yaml:"dist"`
	// URL is the public origin, without the folder. Empty omits absolute addresses.
	URL string `yaml:"url"`
	// Base is the folder the built site is published in, as in /baumkuchen
	// for a project page. Empty means the root.
	Base string `yaml:"base"`
	// Links is the form of the links in a build: bare (/post/x) or slash
	// (/post/x/).
	Links string `yaml:"links"`
	// Robots tells crawlers whether they may visit the site.
	Robots string `yaml:"robots"`
	// AITraining tells crawlers whether they may use the writing for AI training.
	AITraining string `yaml:"ai_training"`
	// LLMS publishes a Markdown index at /llms.txt.
	LLMS bool `yaml:"llms"`
	// Addr is where the server listens.
	Addr string `yaml:"addr"`
}

// Set puts a value on a setting by its name.
//
// It is how a flag beats the file: the flag is named, and the setting it
// names takes its value.
func (f *File) Set(name, value string) {
	switch name {
	case "title":
		f.Title = value
	case "lang":
		f.Lang = value
	case "author":
		f.Author = value
	case "heading":
		f.Heading = value
	case "description":
		f.Description = value
	case "image":
		f.Image = value
	case "favicon":
		f.Favicon = value
	case "posts":
		f.Posts = value
	case "dist":
		f.Dist = value
	case "url":
		f.URL = value
	case "base":
		f.Base = value
	case "links":
		f.Links = value
	case "robots":
		f.Robots = value
	case "addr":
		f.Addr = value
	}
}

// Written gives the names of the settings a file wrote down.
//
// A setting that is not in the file is not written: only the default in the
// code stands for it. This tells the two apart, so a caller knows whether a
// line was chosen or only inherited.
func Written(raw []byte) map[string]bool {
	out := map[string]bool{}
	var fields map[string]yaml.Node
	if err := yaml.Unmarshal(raw, &fields); err != nil {
		return out
	}
	for name := range fields {
		out[name] = true
	}
	return out
}

// DefaultDescription is the description of a site that does not set one.
const DefaultDescription = "A blog that lets you choose how deep you read: Sentence, Paragraph, Short, Medium or Long."

// Defaults are what a site holds before its settings file is read.
//
// The address is the loopback one: a server that answers only this machine
// is the safe first answer, and a writer who wants it on the network says so.
func Defaults() File {
	return File{
		Title:       "Four Depths",
		Lang:        "en",
		Description: DefaultDescription,
		Posts:       "posts",
		Dist:        "dist",
		URL:         "",
		Base:        "",
		Links:       LinksBare,
		Robots:      RobotsAllow,
		Addr:        "127.0.0.1:8080",
	}
}

// WithFavicon gives the settings file with the picture on the tab changed.
//
// The file is read and written as YAML, so the comments in it stay. The
// picture is named by the name it has inside the program: a program that
// carries its settings carries the picture with it, and the picture is read
// from there.
//
// A file with no picture on the tab in it is given one.
func WithFavicon(raw []byte, name string) ([]byte, error) {
	var doc yaml.Node
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		return nil, err
	}
	if len(doc.Content) == 0 || doc.Content[0].Kind != yaml.MappingNode {
		// an empty file: there is nothing to change, and the picture is
		// the one in the writing
		return raw, nil
	}
	mapping := doc.Content[0]
	found := false
	for i := 0; i+1 < len(mapping.Content); i += 2 {
		key := mapping.Content[i]
		if key.Value != "favicon" {
			continue
		}
		value := mapping.Content[i+1]
		value.Kind = yaml.ScalarNode
		value.Tag = "!!str"
		value.Value = name
		value.Content = nil
		value.Style = 0
		found = true
	}
	if !found {
		mapping.Content = append(mapping.Content,
			&yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: "favicon"},
			&yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: name})
	}
	out, err := yaml.Marshal(&doc)
	if err != nil {
		return nil, err
	}
	return out, nil
}

// Load reads the settings from what is written, on top of the defaults. It is
// how the settings inside the program are read: the same file, wherever it
// came from.
//
// An empty file is a legal file: it says nothing, so the defaults stand. So is
// a file of only comments and blank lines: the decoder reports the end of the
// stream, and with no setting in it that is the same as an empty file.
func Load(raw []byte) (File, error) {
	file, err := DecodeSettings(raw)
	if err != nil {
		return Defaults(), err
	}
	if err := ValidLang(file.Lang); err != nil {
		return Defaults(), err
	}
	if err := ValidAITraining(file.AITraining); err != nil {
		return Defaults(), err
	}
	origin, err := cleanURL(file.URL)
	if err != nil {
		return Defaults(), err
	}
	file.URL = origin
	return file, nil
}

var langTag = regexp.MustCompile(`^[A-Za-z]{1,8}(-[A-Za-z0-9]{1,8})*$`)

// ValidLang checks the shape of the tag without looking up registered languages.
func ValidLang(value string) error {
	if !langTag.MatchString(value) {
		return fmt.Errorf("lang: %q is not a language tag. Use a tag such as en or de-CH", value)
	}
	return nil
}

// cleanURL accepts an origin with or without its final slash.
func cleanURL(value string) (string, error) {
	if err := ValidURL(value); err != nil {
		return "", err
	}
	return strings.TrimSuffix(value, "/"), nil
}

// ValidLLMS refuses llms: true without a url, because the index lists
// absolute links.
func ValidLLMS(url string, llms bool) error {
	if llms && url == "" {
		return errors.New("llms: true requires url, such as https://example.com")
	}
	return nil
}

// ValidURL accepts an empty setting or the public origin of the site.
func ValidURL(value string) error {
	if value == "" {
		return nil
	}
	invalid := errors.New("url: give an http or https origin such as https://example.com. Use base for a folder")
	u, err := url.Parse(value)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") ||
		u.Hostname() == "" || u.User != nil || strings.HasSuffix(u.Host, ":") ||
		(u.Path != "" && u.Path != "/") || strings.ContainsAny(value, "?#") {
		return invalid
	}
	if port := u.Port(); port != "" {
		if _, err := strconv.ParseUint(port, 10, 16); err != nil {
			return invalid
		}
	}
	return nil
}

// The forms a link can take in a build.
const (
	LinksBare  = "bare"
	LinksSlash = "slash"
)

// ValidLinks refuses a value of the links setting that is not a form. Empty
// means bare.
func ValidLinks(v string) error {
	switch v {
	case "", LinksBare, LinksSlash:
		return nil
	}
	return fmt.Errorf("links: %q is not one of bare, slash", v)
}

const (
	RobotsAllow = "allow"
	RobotsBlock = "block"
)

// ValidRobots checks the rule for all crawlers.
func ValidRobots(v string) error {
	switch v {
	case RobotsAllow, RobotsBlock:
		return nil
	}
	return fmt.Errorf("robots: %q is not one of allow, block", v)
}

const (
	AITrainingAllow = "allow"
	AITrainingBlock = "block"
)

// ValidAITraining checks the preference for AI training.
func ValidAITraining(v string) error {
	switch v {
	case "", AITrainingAllow, AITrainingBlock:
		return nil
	}
	return fmt.Errorf("ai_training: %q is not one of allow, block", v)
}

// DecodeSettings reads the same YAML as Load, leaving value checks to the caller
// so a report can show more than one mistake.
func DecodeSettings(raw []byte) (File, error) {
	file := Defaults()
	if len(bytes.TrimSpace(raw)) == 0 {
		return file, nil
	}
	// UnmarshalStrict in spirit: an unknown key is a typo, and a typo that is
	// swallowed is a setting that quietly does nothing.
	dec := yaml.NewDecoder(bytes.NewReader(raw))
	dec.KnownFields(true)
	if err := dec.Decode(&file); err != nil {
		if errors.Is(err, io.EOF) {
			return Defaults(), nil
		}
		return Defaults(), err
	}
	return file, nil
}

// FeedOff gives the reason the feed is off, or an empty string when it is on.
func FeedOff(origin string) string {
	if origin == "" {
		return "no url"
	}
	return ""
}

// SitemapOff gives the reason the sitemap is off.
func SitemapOff(origin string, blocked bool) string {
	if blocked {
		return "robots block crawlers"
	}
	return FeedOff(origin)
}

// LLMSOff gives the reason the Markdown index is off.
func LLMSOff(enabled, blocked bool) string {
	if !enabled {
		return "llms is false"
	}
	if blocked {
		return "robots block crawlers"
	}
	return ""
}
