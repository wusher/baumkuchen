package blog

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"
)

// jpegOrientation reads the EXIF orientation of a JPEG: 1 to 8, as the camera
// wrote it. A JPEG with no EXIF block, or no orientation in it, is upright and
// gives 1. A block it cannot read, or a value outside 1 to 8, is an error: the
// caller cannot tell how the picture should be shown.
//
// The build writes a picture again without its EXIF block, so the turn a
// viewer would have made has to be made in the pixels first.
func jpegOrientation(data []byte) (int, error) {
	if len(data) < 4 || data[0] != 0xFF || data[1] != 0xD8 {
		return 1, nil
	}
	rest := data[2:]
	for len(rest) >= 4 {
		if rest[0] != 0xFF {
			return 1, nil
		}
		marker := rest[1]
		if marker == 0xFF { // fill byte
			rest = rest[1:]
			continue
		}
		// the entropy-coded data starts here: no EXIF block follows
		if marker == 0xDA || marker == 0xD9 {
			return 1, nil
		}
		if marker == 0x01 || (marker >= 0xD0 && marker <= 0xD7) {
			rest = rest[2:]
			continue
		}
		n := int(binary.BigEndian.Uint16(rest[2:4]))
		if n < 2 || 2+n > len(rest) {
			return 1, nil
		}
		body := rest[4 : 2+n]
		if marker == 0xE1 && bytes.HasPrefix(body, []byte("Exif\x00\x00")) {
			return exifOrientation(body[6:])
		}
		rest = rest[2+n:]
	}
	return 1, nil
}

// exifOrientation finds the orientation tag (0x0112) in the first directory of
// a TIFF structure.
func exifOrientation(tiff []byte) (int, error) {
	bad := errors.New("the EXIF block of this picture cannot be read")
	if len(tiff) < 8 {
		return 0, bad
	}
	var order binary.ByteOrder
	switch string(tiff[:4]) {
	case "II*\x00":
		order = binary.LittleEndian
	case "MM\x00*":
		order = binary.BigEndian
	default:
		return 0, bad
	}
	off := uint64(order.Uint32(tiff[4:8]))
	if off+2 > uint64(len(tiff)) {
		return 0, bad
	}
	count := uint64(order.Uint16(tiff[off : off+2]))
	entries := off + 2
	if entries+count*12 > uint64(len(tiff)) {
		return 0, bad
	}
	for i := uint64(0); i < count; i++ {
		e := tiff[entries+i*12 : entries+i*12+12]
		if order.Uint16(e[:2]) != 0x0112 {
			continue
		}
		// a SHORT, one of them, held in the value field itself
		if order.Uint16(e[2:4]) != 3 || order.Uint32(e[4:8]) != 1 {
			return 0, bad
		}
		v := int(order.Uint16(e[8:10]))
		if v < 1 || v > 8 {
			return 0, bad
		}
		return v, nil
	}
	return 1, nil
}

// orient gives a picture as a viewer shows it for an EXIF orientation: 2 is
// mirrored, 3 turned half way, 4 mirrored top to bottom, 5 and 7 mirrored on a
// diagonal, 6 turned a quarter clockwise and 8 a quarter counter-clockwise.
// Orientation 1 comes back untouched.
func orient(img image.Image, orientation int) image.Image {
	if orientation < 2 || orientation > 8 {
		return img
	}
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	dw, dh := w, h
	if orientation >= 5 {
		dw, dh = h, w
	}
	dst := image.NewRGBA(image.Rect(0, 0, dw, dh))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			var nx, ny int
			switch orientation {
			case 2:
				nx, ny = w-1-x, y
			case 3:
				nx, ny = w-1-x, h-1-y
			case 4:
				nx, ny = x, h-1-y
			case 5:
				nx, ny = y, x
			case 6:
				nx, ny = h-1-y, x
			case 7:
				nx, ny = h-1-y, w-1-x
			case 8:
				nx, ny = y, w-1-x
			}
			dst.Set(nx, ny, img.At(b.Min.X+x, b.Min.Y+y))
		}
	}
	return dst
}
