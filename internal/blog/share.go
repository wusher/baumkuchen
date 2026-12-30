package blog

import (
	"html"
	"image"
	_ "image/gif"
	"io/fs"
	"net/url"
	"path"
	"strings"

	_ "golang.org/x/image/webp"
)

type shareImage struct {
	URL, Alt      string
	Width, Height int
}

// A build skips hidden files and folders.
func shareImageName(name string) bool {
	if !fs.ValidPath(name) || strings.ContainsAny(name, ":\\") || strings.HasPrefix(name, ".") || strings.Contains(name, "/.") {
		return false
	}
	switch strings.ToLower(path.Ext(name)) {
	case ".jpg", ".jpeg", ".png", ".gif", ".webp":
		return true
	}
	return false
}

func (s *Site) hasImage(name string) bool {
	info, err := fs.Stat(s.media, name)
	return err == nil && info.Mode().IsRegular()
}

// decodableImage says whether the file holds a picture the program can read.
// A file with a picture name can still hold something else, such as an SVG.
func (s *Site) decodableImage(name string) bool {
	f, err := s.media.Open(name)
	if err != nil {
		return false
	}
	defer f.Close()
	_, _, err = image.DecodeConfig(f)
	return err == nil
}

// A picture named in the front matter can still have alt text in the post.
func (s *Site) postImage(p *Post) (string, string) {
	for _, level := range p.Levels {
		body := markupComment.ReplaceAllString(string(level.HTML), "")
		for _, tag := range markupTag.FindAllString(body, -1) {
			if len(tag) < 5 || !strings.EqualFold(tag[:4], "<img") || !isSpace(tag[4]) {
				continue
			}
			var src, alt string
			for _, m := range markupAttr.FindAllStringSubmatch(tag, -1) {
				value := html.UnescapeString(m[2] + m[3] + m[4])
				switch strings.ToLower(m[1]) {
				case "src":
					src = strings.TrimSpace(value)
				case "alt":
					alt = value
				}
			}
			ref, local := strings.CutPrefix(src, "/media/")
			if !local {
				continue
			}
			name := pictureName(ref)
			if p.Image != "" && name != p.Image {
				continue
			}
			if shareImageName(name) && s.hasImage(name) && s.decodableImage(name) {
				return name, alt
			}
		}
	}
	return p.Image, ""
}

func (s *Site) shareImage(p *Post, built fs.FS) *shareImage {
	var name, alt string
	if p != nil {
		name, alt = s.postImage(p)
	}
	if name == "" {
		name = s.image
	}
	if !shareImageName(name) || !s.hasImage(name) || !s.decodableImage(name) {
		return nil
	}
	u := url.URL{Path: "/media/" + name}
	pic := &shareImage{URL: s.AbsoluteURL(u.EscapedPath()), Alt: alt}
	if built != nil {
		if f, err := built.Open(name); err == nil {
			defer f.Close()
			if size, _, err := image.DecodeConfig(f); err == nil {
				pic.Width, pic.Height = size.Width, size.Height
			}
		}
	}
	return pic
}
