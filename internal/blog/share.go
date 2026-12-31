package blog

import (
	"errors"
	"image"
	_ "image/gif"
	"io/fs"
	"net/url"
	"path"
	"strings"

	_ "golang.org/x/image/webp"
	"golang.org/x/net/html"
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

func hasImage(media fs.FS, name string) bool {
	info, err := fs.Stat(media, name)
	return err == nil && info.Mode().IsRegular()
}

// decodableImage says whether the file holds a picture the program can read.
// A file with a picture name can still hold something else, such as an SVG.
func decodableImage(media fs.FS, name string) bool {
	f, err := media.Open(name)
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
		z := html.NewTokenizer(strings.NewReader(string(level.HTML)))
		for kind := z.Next(); kind != html.ErrorToken; kind = z.Next() {
			if kind != html.StartTagToken && kind != html.SelfClosingTagToken {
				continue
			}
			tag, more := z.TagName()
			if string(tag) == "noscript" {
				// The content is markup when scripts are off.
				z.NextIsNotRawText()
				continue
			}
			if string(tag) != "img" {
				continue
			}
			var src, srcset, alt string
			for more {
				key, value, next := z.TagAttr()
				more = next
				switch string(key) {
				case "src":
					src = strings.TrimSpace(string(value))
				case "srcset":
					srcset = string(value)
				case "alt":
					alt = string(value)
				}
			}
			// The srcset is only read when the src gives no usable picture.
			candidates := []string{src}
			rewriteSrcset([]byte(srcset), func(u []byte) []byte {
				candidates = append(candidates, strings.TrimSpace(string(u)))
				return u
			})
			for _, candidate := range candidates {
				ref, local := strings.CutPrefix(candidate, "/media/")
				if !local {
					continue
				}
				name := pictureName(ref)
				if p.Image != "" && name != p.Image {
					continue
				}
				if CheckShareImage(s.media, name) == nil {
					return name, alt
				}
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
	if CheckShareImage(s.media, name) != nil {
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

var errImageName = errors.New("not a supported image name")
var errImageData = errors.New("not a PNG, JPEG, GIF or WebP picture")

// CheckShareImage distinguishes a missing picture from one the site cannot use.
func CheckShareImage(media fs.FS, name string) error {
	if !shareImageName(name) {
		return errImageName
	}
	if !hasImage(media, name) {
		return fs.ErrNotExist
	}
	if !decodableImage(media, name) {
		return errImageData
	}
	return nil
}
