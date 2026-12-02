package blog

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/jpeg"
	"os"
	"path/filepath"
	"testing"
)

// exifBlock is an APP1 segment that holds one orientation tag, in the byte
// order given.
func exifBlock(order binary.ByteOrder, tiffMagic string, orientation uint16) []byte {
	var tiff bytes.Buffer
	tiff.WriteString(tiffMagic)
	put := func(v any) { _ = binary.Write(&tiff, order, v) }
	put(uint32(8))      // first directory
	put(uint16(1))      // one entry
	put(uint16(0x0112)) // orientation
	put(uint16(3))      // SHORT
	put(uint32(1))      // one value
	put(orientation)    // the value
	put(uint16(0))      // padding of the value field
	put(uint32(0))      // no next directory
	body := append([]byte("Exif\x00\x00"), tiff.Bytes()...)
	seg := []byte{0xFF, 0xE1, 0, 0}
	binary.BigEndian.PutUint16(seg[2:], uint16(len(body)+2))
	return append(seg, body...)
}

// withExif puts an EXIF block straight after the start of a JPEG.
func withExif(t *testing.T, jpg, block []byte) []byte {
	t.Helper()
	if len(jpg) < 2 || jpg[0] != 0xFF || jpg[1] != 0xD8 {
		t.Fatal("not a JPEG")
	}
	out := append([]byte{}, jpg[:2]...)
	out = append(out, block...)
	return append(out, jpg[2:]...)
}

var (
	red    = color.RGBA{220, 30, 30, 255}
	green  = color.RGBA{30, 200, 30, 255}
	blue   = color.RGBA{30, 30, 220, 255}
	yellow = color.RGBA{230, 220, 30, 255}
)

// quadrants draws four blocks of flat colour, so that a turn or a mirror shows
// in where each colour ends up: red top left, green top right, blue bottom
// left, yellow bottom right.
func quadrants(w, h int) image.Image {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			c := red
			switch {
			case x >= w/2 && y >= h/2:
				c = yellow
			case x >= w/2:
				c = green
			case y >= h/2:
				c = blue
			}
			img.Set(x, y, c)
		}
	}
	return img
}

func quadrantJPEG(t *testing.T, w, h int, block []byte) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := jpeg.Encode(&b, quadrants(w, h), &jpeg.Options{Quality: 100}); err != nil {
		t.Fatal(err)
	}
	if block == nil {
		return b.Bytes()
	}
	return withExif(t, b.Bytes(), block)
}

// near says whether a pixel is the colour wanted, within what JPEG loses.
func near(got color.Color, want color.RGBA) bool {
	r, g, b, _ := got.RGBA()
	d := func(a uint32, w uint8) bool {
		x := int(a>>8) - int(w)
		return x > -40 && x < 40
	}
	return d(r, want.R) && d(g, want.G) && d(b, want.B)
}

// corners checks the colour a quarter of the way in from each corner.
func corners(t *testing.T, img image.Image, tl, tr, bl, br color.RGBA) {
	t.Helper()
	b := img.Bounds()
	at := func(fx, fy int) color.Color { return img.At(b.Min.X+b.Dx()*fx/4, b.Min.Y+b.Dy()*fy/4) }
	for _, c := range []struct {
		name string
		got  color.Color
		want color.RGBA
	}{
		{"top left", at(1, 1), tl},
		{"top right", at(3, 1), tr},
		{"bottom left", at(1, 3), bl},
		{"bottom right", at(3, 3), br},
	} {
		if !near(c.got, c.want) {
			r, g, bl, _ := c.got.RGBA()
			t.Errorf("%s is %d,%d,%d, want about %v", c.name, r>>8, g>>8, bl>>8, c.want)
		}
	}
}

func optimizeTo(t *testing.T, data []byte) (image.Image, []byte) {
	t.Helper()
	to := filepath.Join(t.TempDir(), "out.jpg")
	if _, _, err := optimizeImageBytes(data, to); err != nil {
		t.Fatal(err)
	}
	built, err := os.ReadFile(to)
	if err != nil {
		t.Fatal(err)
	}
	img, _, err := image.Decode(bytes.NewReader(built))
	if err != nil {
		t.Fatal(err)
	}
	return img, built
}

// A small landscape JPEG that a camera marked as turned (orientation 6) comes
// out of the build as a portrait picture that shows what the viewer showed.
func TestOptimizeKeepsTheTurnOfASmallPicture(t *testing.T) {
	// arrange: 120 x 80, EXIF orientation 6 (turn a quarter clockwise)
	data := quadrantJPEG(t, 120, 80, exifBlock(binary.LittleEndian, "II*\x00", 6))

	// act
	img, built := optimizeTo(t, data)

	// assert
	if bytes.Equal(built, data) {
		t.Fatal("the build copied the picture as it was: the test does not reach the turn")
	}
	w, h := bounds2(img)
	if w != 80 || h != 120 {
		t.Fatalf("the picture is %dx%d, want 80x120: it was left lying on its side", w, h)
	}
	// a quarter turn clockwise: bottom left -> top left, top left -> top right
	corners(t, img, blue, red, yellow, green)
}

// A mirrored orientation (5: mirrored on the main diagonal) is made in the
// pixels too, and a big-endian EXIF block is read.
func TestOptimizeKeepsTheMirrorOfAPicture(t *testing.T) {
	// arrange
	data := quadrantJPEG(t, 120, 80, exifBlock(binary.BigEndian, "MM\x00*", 5))

	// act
	img, _ := optimizeTo(t, data)

	// assert
	w, h := bounds2(img)
	if w != 80 || h != 120 {
		t.Fatalf("the picture is %dx%d, want 80x120", w, h)
	}
	// transpose: top left stays, top right -> bottom left, bottom left -> top right
	corners(t, img, red, blue, green, yellow)
}

// The turn comes before the scale: a wide picture turned a quarter is limited
// in its new width, so it is 1600 wide and its height follows.
func TestOptimizeTurnsBeforeItScales(t *testing.T) {
	// arrange: 3000 x 2000 turned is 2000 x 3000, which is still too wide
	data := quadrantJPEG(t, 3000, 2000, exifBlock(binary.LittleEndian, "II*\x00", 6))

	// act
	img, _ := optimizeTo(t, data)

	// assert
	w, h := bounds2(img)
	if w != maxImageWidth || h != 3000*maxImageWidth/2000 {
		t.Fatalf("the picture is %dx%d, want %dx%d", w, h, maxImageWidth, 3000*maxImageWidth/2000)
	}
	corners(t, img, blue, red, yellow, green)
}

// An orientation of 1 changes nothing.
func TestOptimizeLeavesAnUprightPictureUpright(t *testing.T) {
	// arrange
	data := quadrantJPEG(t, 120, 80, exifBlock(binary.LittleEndian, "II*\x00", 1))

	// act
	img, _ := optimizeTo(t, data)

	// assert
	if w, h := bounds2(img); w != 120 || h != 80 {
		t.Fatalf("the picture is %dx%d, want 120x80", w, h)
	}
	corners(t, img, red, green, blue, yellow)
}

// When the turn cannot be read the build keeps the original bytes, with the
// tag in them, so the viewer still turns the picture.
func TestOptimizeKeepsTheBytesWhenTheTurnIsUnreadable(t *testing.T) {
	for name, block := range map[string][]byte{
		"a value outside 1 to 8":          exifBlock(binary.LittleEndian, "II*\x00", 9),
		"a value of zero":                 exifBlock(binary.LittleEndian, "II*\x00", 0),
		"a byte order mark that is wrong": exifBlock(binary.LittleEndian, "XX*\x00", 6),
	} {
		t.Run(name, func(t *testing.T) {
			// arrange
			data := quadrantJPEG(t, 120, 80, block)

			// act
			_, built := optimizeTo(t, data)

			// assert
			if !bytes.Equal(built, data) {
				t.Error("the picture was written again though its turn is not known")
			}
		})
	}
}

// A picture the build cannot make smaller still keeps its tag, and with it its
// turn: the original is copied.
func TestOptimizeKeepsATurnedPictureItCannotShrink(t *testing.T) {
	// arrange: a tiny picture, where the new file is not smaller
	data := quadrantJPEG(t, 8, 4, exifBlock(binary.LittleEndian, "II*\x00", 6))

	// act
	_, built := optimizeTo(t, data)

	// assert: the original with its tag, or a picture already turned
	img, _, err := image.Decode(bytes.NewReader(built))
	if err != nil {
		t.Fatal(err)
	}
	if w, h := bounds2(img); !bytes.Equal(built, data) && (w != 4 || h != 8) {
		t.Errorf("the turn was lost: the picture is %dx%d with no tag", w, h)
	}
}

// Each orientation turns or mirrors a 3 x 2 picture the way a viewer does.
func TestOrientMakesEachOfTheEightViews(t *testing.T) {
	// arrange
	src := image.NewGray(image.Rect(0, 0, 3, 2))
	copy(src.Pix, []uint8{
		'a', 'b', 'c',
		'd', 'e', 'f',
	})
	cases := []struct {
		orientation int
		w, h        int
		want        string // rows, top to bottom
	}{
		{1, 3, 2, "abcdef"},
		{2, 3, 2, "cbafed"},
		{3, 3, 2, "fedcba"},
		{4, 3, 2, "defabc"},
		{5, 2, 3, "adbecf"},
		{6, 2, 3, "daebfc"},
		{7, 2, 3, "fcebda"},
		{8, 2, 3, "cfbead"},
	}
	for _, c := range cases {
		// act
		got := orient(src, c.orientation)

		// assert
		b := got.Bounds()
		if b.Dx() != c.w || b.Dy() != c.h {
			t.Errorf("orientation %d is %dx%d, want %dx%d", c.orientation, b.Dx(), b.Dy(), c.w, c.h)
			continue
		}
		var s []byte
		for y := 0; y < b.Dy(); y++ {
			for x := 0; x < b.Dx(); x++ {
				r, _, _, _ := got.At(x, y).RGBA()
				s = append(s, byte(r>>8))
			}
		}
		if string(s) != c.want {
			t.Errorf("orientation %d reads %q, want %q", c.orientation, s, c.want)
		}
	}
}

func bounds2(img image.Image) (int, int) { return img.Bounds().Dx(), img.Bounds().Dy() }

// A wide picture turned a quarter counter-clockwise (orientation 8) keeps its
// turn through the build, as orientation 6 does.
func TestOptimizeTurnsAWidePictureCounterClockwise(t *testing.T) {
	// arrange: 3000 x 2000 turned is 2000 x 3000, which is still too wide
	data := quadrantJPEG(t, 3000, 2000, exifBlock(binary.LittleEndian, "II*\x00", 8))

	// act
	img, _ := optimizeTo(t, data)

	// assert
	w, h := bounds2(img)
	if w != maxImageWidth || h != 3000*maxImageWidth/2000 {
		t.Fatalf("the picture is %dx%d, want %dx%d", w, h, maxImageWidth, 3000*maxImageWidth/2000)
	}
	// top right -> top left, top left -> bottom left, bottom left -> bottom right
	corners(t, img, green, yellow, red, blue)
}
