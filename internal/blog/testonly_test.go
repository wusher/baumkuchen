package blog

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/wusher/baumkuchen/internal/content"
)

// helpers that only the tests use; the program takes the other paths.

// Serve answers on addr until it cannot, or until the program is told to
// stop. Ctrl+C lets the requests in flight finish before the server goes.
func (s *Site) Serve(addr string) error {
	ln, err := s.Listen(addr)
	if err != nil {
		return err
	}
	defer ln.Close()
	return s.ServeOn(ln)
}

// Export writes the whole site into dir as plain files.
func (s *Site) Export(dir string) (int, error) {
	return s.ExportWith(dir, false)
}

// NewStore reads the posts in the folder at dir.
func NewStore(dir string) *Store {
	return NewStoreFrom(content.NewDir(dir))
}

// ParsePost reads one markdown file from disk.
func ParsePost(file string) (*Post, error) {
	dir, name := filepath.Split(file)
	p, err := parsePost(content.NewDir(dir), name)
	if err != nil {
		return nil, err
	}
	p.File = file
	return p, nil
}

// LoadFile reads the settings, on top of the defaults. A file that is not
// there is not a fault: the defaults stand, and the caller is told so it can
// keep quiet or say something.
func LoadFile(path string) (File, bool, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return Defaults(), false, nil
		}
		return Defaults(), false, err
	}
	file, err := Load(raw)
	if err != nil {
		return Defaults(), true, fmt.Errorf("%s: %w", path, err)
	}
	return file, true, nil
}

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

// Read gives the reading time of the whole post.
func (p *Post) Read() string { return cardTime(p.Words()) }

// Words gives the word count of all the levels.
func (p *Post) Words() int {
	n := 0
	for _, l := range p.Levels {
		n += l.Words
	}
	return n
}
