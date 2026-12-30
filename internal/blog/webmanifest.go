package blog

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"image/png"
	"io/fs"

	"github.com/wusher/baumkuchen/internal/content"
)

const (
	touchIconName   = "apple-touch-icon.png"
	webmanifestName = "site.webmanifest"
	lightPaper      = "#fbfaf7"
)

// ReadTouchIcon checks the picture beside the posts before serving or bundling it.
// A site without one leaves the choice to the phone.
func ReadTouchIcon(src content.Source) ([]byte, error) {
	data, err := src.Read(touchIconName)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read %s from %s: %w", touchIconName, src.Label(), err)
	}
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("%s in %s is not a valid PNG: %w", touchIconName, src.Label(), err)
	}
	if size := img.Bounds().Size(); size.X != size.Y || size.X < 180 {
		return nil, fmt.Errorf("%s in %s must be square and at least 180 pixels wide", touchIconName, src.Label())
	}
	return data, nil
}

func (s *Site) makeWebmanifest(base string) ([]byte, error) {
	// Only HTML goes through withLinks, so put the base on every address here.
	root := base + "/"
	icons := []map[string]string{}
	for _, icon := range []favicon{s.touchIcon, s.favicon} {
		if icon.name != "" {
			icons = append(icons, map[string]string{"src": root + icon.name, "type": icon.mediaType})
		}
	}
	return json.Marshal(map[string]any{
		"name":             s.title,
		"short_name":       s.title,
		"start_url":        root,
		"scope":            root,
		"display":          "browser",
		"background_color": lightPaper,
		"theme_color":      lightPaper,
		"icons":            icons,
	})
}
