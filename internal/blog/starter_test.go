package blog

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestNewPostRoundTrip(t *testing.T) {
	date := time.Date(2026, 12, 30, 0, 0, 0, 0, time.UTC)
	const title = "Why rivers meander"
	for _, tc := range []struct {
		tag   string
		draft bool
	}{
		{"geography", true},
		{"", false},
	} {
		text := NewPost(title, date, tc.tag, tc.draft)
		if tc.tag == "" && strings.Contains(text, "\ntag:") {
			t.Errorf("empty tag in %q", text)
		}
		if !tc.draft && strings.Contains(text, "\ndraft:") {
			t.Errorf("unexpected draft line in %q", text)
		}
		var headings strings.Builder
		for _, spec := range levelSpec {
			headings.WriteString("\n# " + spec.Label + "\n")
		}
		if !strings.HasSuffix(text, "\n# "+title+"\n"+headings.String()) {
			t.Errorf("expected empty depths in order, got %q", text)
		}

		file := filepath.Join(t.TempDir(), "rivers.md")
		if err := os.WriteFile(file, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		p, err := ParsePost(file)
		if err != nil {
			t.Fatal(err)
		}
		if p.Title != title || !p.Date.Equal(date) || p.Tag != tc.tag || p.Draft != tc.draft {
			t.Errorf("parsed %q as %q, %v, %q, draft %t", text, p.Title, p.Date, p.Tag, p.Draft)
		}
	}
}
