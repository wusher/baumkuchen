// The pictures. A writer puts a full-size photograph beside the posts, and the
// server shows it as it is. The build is the only step that makes it smaller,
// so nothing a writer does can lose the original.
package blog

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"

	"golang.org/x/image/draw"
)

const (
	// maxImageWidth is as wide as a picture needs to be, full screen, on a
	// large display. Anything wider is only weight.
	maxImageWidth = 1600
	// jpegQuality keeps the grain of a photograph at about a third of the
	// bytes. Above this the file grows faster than the picture improves.
	jpegQuality = 82
)

// optimizeImage writes a copy of from at to, made smaller where it can be, and
// gives the size of the source and the size of what it wrote.
//
// It never makes a file worse. A file it cannot read as a picture, a format it
// does not encode, and a picture whose new form is no smaller are all copied
// byte for byte. Only the build folder is written; the source is never touched.
func optimizeImage(from, to string) (int64, int64, error) {
	data, err := os.ReadFile(from)
	if err != nil {
		return 0, 0, fmt.Errorf("read %s: %w", filepath.Base(from), err)
	}
	src, dst, err := optimizeImageBytes(data, to)
	if err != nil {
		return 0, 0, err
	}
	return src, dst, nil
}

// optimizeImageBytes writes the bytes of a picture at to, made smaller where
// it can be, and gives the size of what it was given and the size of what it
// wrote.
//
// It never makes a picture worse. One it cannot read, a format it does not
// encode, and a picture whose new form is no smaller are all written as they
// came.
func optimizeImageBytes(data []byte, to string) (int64, int64, error) {
	src := int64(len(data))
	small, err := shrinkBytes(data)
	if err != nil || int64(len(small)) >= src {
		if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
			return src, 0, err
		}
		if err := os.WriteFile(to, data, 0o644); err != nil {
			return src, 0, err
		}
		return src, src, nil
	}
	if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
		return src, 0, err
	}
	if err := os.WriteFile(to, small, 0o644); err != nil {
		return src, 0, err
	}
	return src, int64(len(small)), nil
}

// shrinkBytes reads a picture from its bytes, scales it down to the limit, and
// encodes it again in the format it came in. A JPEG that a viewer would turn
// by its EXIF orientation is turned in the pixels first.
//
// An animated PNG is left alone: decoding it keeps only the first frame, so
// writing it again would throw the animation away.
func shrinkBytes(data []byte) ([]byte, error) {
	if isAnimatedPNG(data) {
		return nil, errors.New("an animated PNG is copied as it is, so its frames are kept")
	}
	img, format, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	if format == "jpeg" {
		// The encoder drops the EXIF block, and with it the turn a viewer
		// makes. Make the turn in the pixels first, before the picture is
		// scaled. If the turn cannot be read, the file is copied as it is.
		orientation, err := jpegOrientation(data)
		if err != nil {
			return nil, err
		}
		img = orient(img, orientation)
	}
	img = scaleDown(img, maxImageWidth)

	var out bytes.Buffer
	switch format {
	case "jpeg":
		err = jpeg.Encode(&out, img, &jpeg.Options{Quality: jpegQuality})
	case "png":
		enc := png.Encoder{CompressionLevel: png.BestCompression}
		err = enc.Encode(&out, img)
	default:
		return nil, fmt.Errorf("a picture in %s is a format the build leaves alone", format)
	}
	if err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

// scaleDown gives a picture no wider than max, and keeps its shape. A picture
// that is already narrow enough comes back untouched.
func scaleDown(img image.Image, max int) image.Image {
	b := img.Bounds()
	if b.Dx() <= max {
		return img
	}
	h := b.Dy() * max / b.Dx()
	if h < 1 {
		h = 1
	}
	dst := image.NewRGBA(image.Rect(0, 0, max, h))
	draw.CatmullRom.Scale(dst, dst.Bounds(), img, b, draw.Src, nil)
	return dst
}

// isAnimatedPNG says whether data is a PNG that holds an animation: it has an
// animation control chunk (acTL) ahead of its first image data. It walks the
// chunks by their lengths, and stops at the first image data, at the end, or
// at a chunk that does not fit.
func isAnimatedPNG(data []byte) bool {
	const signature = "\x89PNG\r\n\x1a\n"
	if !bytes.HasPrefix(data, []byte(signature)) {
		return false
	}
	rest := data[len(signature):]
	for len(rest) >= 12 {
		n := uint64(binary.BigEndian.Uint32(rest[:4]))
		if n+12 > uint64(len(rest)) {
			return false
		}
		switch string(rest[4:8]) {
		case "acTL":
			return true
		case "IDAT", "IEND":
			return false
		}
		rest = rest[n+12:]
	}
	return false
}
