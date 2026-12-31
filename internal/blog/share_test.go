package blog

import (
	"fmt"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestShareImageOrder(t *testing.T) {
	// Generated with gif.Encode. Importing image/gif here would register
	// the decoder even if share.go stopped importing it.
	const gif1x1 = "GIF89a\x01\x00\x01\x00\x80\x00\x00\x00\x00\x00\xff\xff\xff" +
		",\x00\x00\x00\x00\x01\x00\x01\x00\x00\x02\x02\x44\x01\x00;"
	const webp1x1 = "RIFF\x1a\x00\x00\x00WEBPVP8L\x0d\x00\x00\x00" +
		"\x2f\x00\x00\x00\x10\x07\x10\x11\x11\x88\x88\xfe\x07\x00"
	const svg = "![drawing](/media/map.svg)"
	const pictures = svg + " ![A & B](/media/first%20one.png?v=2#left) ![Last](/media/last.webp)"
	for _, tc := range []struct {
		title, front, body, site, want, alt string
	}{
		{"front matter", "last.webp", pictures, "site.gif", "last.webp", "Last"},
		{"GIF front matter", "site.gif", pictures, "", "site.gif", ""},
		{"GIF in post", "", "![Drawing](/media/site.gif)", "", "site.gif", "Drawing"},
		{"WebP in post", "", "![Last](/media/last.webp)", "", "last.webp", "Last"},
		{"front matter alone", "other.jpeg", pictures, "site.gif", "other.jpeg", ""},
		{"first picture", "", "[link](/media/other.jpeg) ![away](https://away.org/a.jpg) " + pictures, "site.gif", "first%20one.png", "A &amp; B"},
		{"srcset", "", `<img srcset="/media/last.webp 1x" alt="Real">`, "site.gif", "last.webp", "Real"},
		{"srcset skips", "", `<img src="https://away.org/a.jpg" srcset="https://away.org/b.jpg 1x, /media/map.svg 2x, /media/gone.png 3x, /media/first%20one.png 4x" alt="Skip">`, "site.gif", "first%20one.png", "Skip"},
		{"srcset front matter", "other.jpeg", `<img srcset="/media/last.webp 1x" alt="Real">`, "site.gif", "other.jpeg", ""},
		{"site", "", svg, "site.gif", "site.gif", ""},
		{"none", "", svg, "", "", ""},
		{"no origin", "last.webp", pictures, "site.gif", "", ""},
		{"remote", "https://away.org/a.jpg", "", "", "", ""},
	} {
		t.Run(tc.title, func(t *testing.T) {
			dir := t.TempDir()
			images := filepath.Join(dir, "images")
			if err := os.Mkdir(images, 0o755); err != nil {
				t.Fatal(err)
			}
			write(t, images, "map.svg", "<svg/>")
			pngFile(t, images, "first one.png", 4, 4)
			write(t, images, "last.webp", webp1x1)
			jpegFile(t, images, "other.jpeg", 4, 4, 80)
			write(t, images, "site.gif", gif1x1)
			write(t, dir, "one.md", "---\nimage: "+tc.front+"\n---\n# One\n\n# Sentence\n\n"+tc.body+"\n")
			s := testSite(t, dir)
			s.image, s.base, s.links = tc.site, "/blog", LinksSlash
			if tc.title != "no origin" {
				s.origin = "https://example.org"
			}
			w := httptest.NewRecorder()
			s.routes().ServeHTTP(w, httptest.NewRequest("GET", "/post/one", nil))
			page := w.Body.String()
			card := "summary"
			if tc.want != "" {
				if errs := badImages(s.Check()); len(errs) != 0 {
					t.Errorf("unexpected bad images: %v", errs)
				}
				card = "summary_large_image"
				if !strings.Contains(page, `property="og:image" content="https://example.org/blog/media/`+tc.want+`"`) {
					t.Errorf("wrong picture in %s", page)
				}
			} else if strings.Contains(page, "og:image") {
				t.Error("unexpected picture")
			}
			if !strings.Contains(page, `name="twitter:card" content="`+card+`"`) {
				t.Errorf("want card %s", card)
			}
			if strings.Contains(page, "og:image:alt") != (tc.alt != "") || tc.alt != "" && !strings.Contains(page, `property="og:image:alt" content="`+tc.alt+`"`) {
				t.Errorf("want alt %q", tc.alt)
			}
		})
	}
}

func TestShareImageBuiltSize(t *testing.T) {
	s, dir := siteWithPosts(t)
	jpegFile(t, filepath.Join(dir, "images"), "wide.jpg", 2400, 600, 95)
	s.origin, s.image = "https://example.org", "wide.jpg"
	out := t.TempDir()
	if _, err := s.ExportWith(out, false); err != nil {
		t.Fatal(err)
	}
	w, h := bounds(t, filepath.Join(out, "media", "wide.jpg"))
	page, err := os.ReadFile(filepath.Join(out, "index.html"))
	if err != nil {
		t.Fatal(err)
	}
	if w >= 2400 || !strings.Contains(string(page), fmt.Sprintf(`property="og:image:width" content="%d"`, w)) || !strings.Contains(string(page), fmt.Sprintf(`property="og:image:height" content="%d"`, h)) {
		t.Errorf("want the resized dimensions %d x %d", w, h)
	}
}

func TestShareImageSkipsRawText(t *testing.T) {
	const script = `<script>const image = '<img src="/media/hidden.png">';</script>`
	const real = `<img src="/media/real.png" alt="Real">`
	const hidden = `<img src="/media/hidden.png">`
	for _, tc := range []struct {
		title, body, site, want, alt string
	}{
		{"script", script + "\n" + real, "", "real.png", "Real"},
		{"style", `<style>p::after { content: '<img src="/media/hidden.png">'; }</style>` + "\n" + real, "", "real.png", "Real"},
		{"noscript", `<noscript>` + real + `</noscript>`, "", "real.png", "Real"},
		{"self-closing noscript", `<noscript/>` + real + `</noscript>`, "", "real.png", "Real"},
		{"script inside noscript", `<noscript>` + `<script>x = '` + hidden + `';</script></noscript>` + "\n" + real, "", "real.png", "Real"},
		{"xmp", `<xmp>` + hidden + `</xmp>` + "\n" + real, "", "real.png", "Real"},
		{"iframe", `<iframe>` + hidden + `</iframe>` + "\n" + real, "", "real.png", "Real"},
		{"noembed", `<noembed>` + hidden + `</noembed>` + "\n" + real, "", "real.png", "Real"},
		{"noframes", `<noframes>` + hidden + `</noframes>` + "\n" + real, "", "real.png", "Real"},
		{"plaintext", `<plaintext>` + hidden, "", "", ""},
		{"fallback", script, "real.png", "real.png", ""},
		{"none", script, "", "", ""},
	} {
		t.Run(tc.title, func(t *testing.T) {
			dir := t.TempDir()
			images := filepath.Join(dir, "images")
			if err := os.Mkdir(images, 0o755); err != nil {
				t.Fatal(err)
			}
			pngFile(t, images, "hidden.png", 8, 8)
			pngFile(t, images, "real.png", 16, 16)
			write(t, dir, "one.md", "# One\n\n# Sentence\n\nA day.\n\n# Long\n\n"+tc.body+"\n")
			s := testSite(t, dir)
			s.origin, s.base, s.image = "https://site.test", "/blog", tc.site
			w := httptest.NewRecorder()
			s.routes().ServeHTTP(w, httptest.NewRequest("GET", "/post/one", nil))
			out := t.TempDir()
			if _, err := s.ExportWith(out, false); err != nil {
				t.Fatal(err)
			}
			for mode, page := range map[string]string{
				"preview": w.Body.String(),
				"export":  readFile(t, filepath.Join(out, "post", "one", "index.html")),
			} {
				head, _, ok := strings.Cut(page, "</head>")
				if !ok || strings.Contains(head, `content="https://site.test/blog/media/hidden.png"`) {
					t.Errorf("%s: missing head or selected hidden.png", mode)
				}
				if tc.want == "" {
					if strings.Contains(head, "og:image") || strings.Contains(head, "twitter:image") {
						t.Errorf("%s: unexpected image tags", mode)
					}
					continue
				}
				if !strings.Contains(head, `property="og:image" content="https://site.test/blog/media/`+tc.want+`"`) {
					t.Errorf("%s: want %s", mode, tc.want)
				}
				if tc.alt != "" && !strings.Contains(head, `property="og:image:alt" content="`+tc.alt+`"`) {
					t.Errorf("%s: want alt %q", mode, tc.alt)
				}
			}
		})
	}
}

// A file with a picture name that holds an SVG is not a share picture.
func TestShareImageDisguisedSVG(t *testing.T) {
	dir := t.TempDir()
	images := filepath.Join(dir, "images")
	if err := os.Mkdir(images, 0o755); err != nil {
		t.Fatal(err)
	}
	write(t, images, "fake.png", `<svg xmlns="http://www.w3.org/2000/svg"/>`)
	jpegFile(t, images, "real.png", 4, 4, 80)
	write(t, dir, "one.md", "---\n---\n# One\n\n# Sentence\n\n![a](/media/fake.png) ![b](/media/real.png)\n")
	s := testSite(t, dir)
	s.base, s.links, s.origin = "/blog", LinksSlash, "https://site.test"
	w := httptest.NewRecorder()
	s.routes().ServeHTTP(w, httptest.NewRequest("GET", "/post/one", nil))
	if !strings.Contains(w.Body.String(), `og:image" content="https://site.test/blog/media/real.png"`) {
		t.Errorf("want real.png in %s", w.Body.String())
	}
	if errs := badImages(s.Check()); len(errs) != 0 {
		t.Errorf("body pictures: %v", errs)
	}

	write(t, dir, "one.md", "---\nimage: fake.png\n---\n# One\n\n# Sentence\n\nx\n")
	s = testSite(t, dir)
	if errs := badImages(s.Check()); len(errs) != 1 {
		t.Errorf("front matter: %v", errs)
	}
	write(t, dir, "one.md", "---\n---\n# One\n\n# Sentence\n\nx\n")
	s = testSite(t, dir)
	s.image = "fake.png"
	if errs := badImages(s.Check()); len(errs) != 1 {
		t.Errorf("site: %v", errs)
	}
}

func badImages(r Report) []Finding {
	var out []Finding
	for _, f := range r.Findings {
		if f.Kind == KindBadImage {
			out = append(out, f)
		}
	}
	return out
}
