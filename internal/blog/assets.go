package blog

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io/fs"
	"regexp"
	"strings"
)

// Every address the built site uses for its own files (the stylesheet, the
// script, the fonts, the favicon) ends in ?v= and the first 8 hex characters
// of the SHA-256 of the bytes that are served.
//
// Why a query string: a CDN may keep a file for a fixed time and, on
// DigitalOcean App Platform, that cache cannot be turned off. With a new
// address for each new content, a new page can never get an old file. The
// file names, the static/ folder and the manifest stay as they are, and
// http.FileServer ignores the query, so serve needs no new route. Cloudflare
// (the CDN of App Platform) and DigitalOcean Spaces both cache each query
// string apart. If a CDN is found that ignores query strings, the fallback
// is hashed file names (style.3f9a1c2b.css); that is a new decision, and
// this file is the one place that would change.

// assetHash gives the first 8 hex characters of the SHA-256 of b.
func assetHash(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])[:8]
}

var fontURL = regexp.MustCompile(`url\(\s*(["']?)fonts/([^)"'?\s]+)(["']?)\s*\)`)

// stylesheet gives the stylesheet as it is served: each url(fonts/<name>)
// gets ?v=<hash of that font>. A url that points at no file is left alone.
func stylesheet(static fs.FS) ([]byte, error) {
	css, err := fs.ReadFile(static, "static/style.css")
	if err != nil {
		return nil, err
	}
	out := fontURL.ReplaceAllStringFunc(string(css), func(m string) string {
		sub := fontURL.FindStringSubmatch(m)
		b, err := fs.ReadFile(static, "static/fonts/"+sub[2])
		if err != nil {
			return m
		}
		return "url(" + sub[1] + "fonts/" + sub[2] + "?v=" + assetHash(b) + sub[3] + ")"
	})
	return []byte(out), nil
}

// assetTable holds the served stylesheet and the hash of each file under
// static/, keyed by the path below static/.
type assetTable struct {
	css    []byte
	hashes map[string]string
}

func newAssetTable(static fs.FS) (*assetTable, error) {
	css, err := stylesheet(static)
	if err != nil {
		return nil, fmt.Errorf("read stylesheet: %w", err)
	}
	t := &assetTable{css: css, hashes: map[string]string{}}
	sub, err := fs.Sub(static, "static")
	if err != nil {
		return nil, err
	}
	err = fs.WalkDir(sub, ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		if name == "style.css" {
			t.hashes[name] = assetHash(css)
			return nil
		}
		b, err := fs.ReadFile(sub, name)
		if err != nil {
			return err
		}
		t.hashes[name] = assetHash(b)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return t, nil
}

// Static gives /static/<name>?v=<hash> for a template. A name that is not
// under static/ fails the render, so a typo cannot give an address without
// a hash.
func (d pageData) Static(name string) (string, error) {
	if d.assets == nil {
		return "", fmt.Errorf("no static file named %q", name)
	}
	h, ok := d.assets.hashes[strings.TrimPrefix(name, "/")]
	if !ok {
		return "", fmt.Errorf("no static file named %q", name)
	}
	return "/static/" + strings.TrimPrefix(name, "/") + "?v=" + h, nil
}
