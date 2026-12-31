package blog

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	"github.com/wusher/baumkuchen/internal/content"
)

const defaultFavicon = "favicon.svg"

type favicon struct {
	name      string
	mediaType string
	data      []byte
}

// FaviconName gives the name the picture on the tab has.
//
// The name is always favicon.svg, favicon.png or favicon.ico: the tab shows
// one picture at one address, whatever the file was called.
func FaviconName(file string) (string, error) {
	switch strings.ToLower(filepath.Ext(file)) {
	case ".svg":
		return "favicon.svg", nil
	case ".png":
		return "favicon.png", nil
	case ".ico":
		return "favicon.ico", nil
	}
	return "", fmt.Errorf("favicon %q: use an SVG, PNG, or ICO file", file)
}

// faviconType gives the kind of picture a name promises.
func faviconType(ext string) string {
	switch ext {
	case ".png":
		return "image/png"
	case ".ico":
		return "image/x-icon"
	}
	return "image/svg+xml"
}

// loadFavicon reads the picture on the tab.
//
// The picture is named by the settings. A name that is not there names a
// file in the writing: favicon.svg beside the posts, if it is there.
//
// A name that is there is read from the source given for it: a folder on
// the disk of the machine the program runs on, or the files carried inside
// the program. A program that carries its settings carries the picture with
// it, and the name is read inside the program.
//
// With no name at all, the picture in the writing is used: favicon.svg
// beside the posts, if it is there.
func loadFavicon(src content.Source, icon content.Source, file string) (favicon, error) {
	if file == "" {
		data, err := src.Read(defaultFavicon)
		if errors.Is(err, fs.ErrNotExist) {
			return favicon{}, nil
		}
		if err != nil {
			return favicon{}, fmt.Errorf("read %s from %s: %w", defaultFavicon, src.Label(), err)
		}
		if !looksLike(".svg", data) {
			return favicon{}, fmt.Errorf("%s in %s does not read as an SVG", defaultFavicon, src.Label())
		}
		return favicon{name: defaultFavicon, mediaType: "image/svg+xml", data: data}, nil
	}

	name, err := FaviconName(file)
	if err != nil {
		return favicon{}, err
	}
	if icon == nil {
		// no place of its own was given: the picture is in the writing
		icon = src
	}
	data, err := icon.Read(file)
	if err != nil {
		return favicon{}, fmt.Errorf("read the favicon %s from %s: %w", file, icon.Label(), err)
	}
	if _, err := CheckFavicon(file, data); err != nil {
		return favicon{}, err
	}
	return favicon{name: name, mediaType: faviconType(filepath.Ext(name)), data: data}, nil
}

// CheckFavicon says whether the bytes are the picture the name promises, and
// gives the name the picture has inside a program.
//
// The favicon is served and exported as it is, so a settings file that named
// some other kind of file would otherwise publish that file's contents under
// a picture's name. The bundle command asks the same question before it
// writes the picture inside a program, so that no program is made that
// would refuse to run.
func CheckFavicon(file string, data []byte) (string, error) {
	name, err := FaviconName(file)
	if err != nil {
		return "", err
	}
	ext := filepath.Ext(name)
	if !looksLike(ext, data) {
		return "", fmt.Errorf("favicon %q does not read as a %s file", file, strings.TrimPrefix(ext, "."))
	}
	return name, nil
}

// looksLike says whether the bytes begin the way the format begins.
func looksLike(ext string, data []byte) bool {
	switch ext {
	case ".png":
		return bytes.HasPrefix(data, []byte("\x89PNG\r\n\x1a\n"))
	case ".ico":
		return bytes.HasPrefix(data, []byte{0, 0, 1, 0})
	case ".svg":
		head := data
		if len(head) > 512 {
			head = head[:512]
		}
		return bytes.Contains(bytes.ToLower(head), []byte("<svg"))
	}
	return false
}

func (f favicon) serve(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", f.mediaType)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Security-Policy", "sandbox; default-src 'none'; style-src 'unsafe-inline'")
	http.ServeContent(w, r, f.name, time.Time{}, bytes.NewReader(f.data))
}

// InspectFavicon gives the served name, or an empty name if there is no icon.
func InspectFavicon(src, icon content.Source, file string) (string, error) {
	f, err := loadFavicon(src, icon, file)
	return f.name, err
}
