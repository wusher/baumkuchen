package main

import (
	"bytes"
	"image"
	"image/png"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/wusher/baumkuchen/internal/blog"
	"github.com/wusher/baumkuchen/internal/bundle"
	"github.com/wusher/baumkuchen/internal/content"
)

// carried gives the files a program carries inside itself: the writing and
// the settings it was made with.
func carried(settings string, posts map[string]string) fstest.MapFS {
	files := fstest.MapFS{}
	for name, body := range posts {
		files[bundle.Root+"/"+name] = &fstest.MapFile{Data: []byte(body)}
	}
	files[bundle.Root+"/"+settingsName] = &fstest.MapFile{Data: []byte(settings)}
	return files
}

// A program that carries its writing reads the writing it carries: the posts
// line in the settings inside it names a folder, and that folder is the one
// the program runs in, not the one it was made in.
func TestAProgramReadsTheWritingItCarries(t *testing.T) {
	// arrange
	working := t.TempDir()
	write(t, filepath.Join(working, "posts", "other.md"),
		"---\ndate: 2026-01-02\n---\n\n# Other\n\n# Sentence\n\nA line.\n")
	files := carried("title: The Inside One\nposts: posts\n", map[string]string{
		"mine.md": "---\ndate: 2026-01-02\n---\n\n# Mine\n\n# Sentence\n\nA line.\n",
	})
	t.Chdir(working)

	// act
	set, err := findSettings("", "", files)
	if err != nil {
		t.Fatal(err)
	}
	w := &work{cmd: &commandLine{name: "serve", values: map[string]string{}}, bundled: files}
	src, err := w.source(set)
	if err != nil {
		t.Fatal(err)
	}

	// assert
	if src.Label() != "inside the program" {
		t.Errorf("the writing came from %q, want the one inside the program", src.Label())
	}
	posts, err := src.List()
	if err != nil {
		t.Fatal(err)
	}
	if len(posts) != 1 || posts[0] != "mine.md" {
		t.Errorf("the writing is %v, want the one inside the program", posts)
	}
}

// The log says where the writing came from, and a program that carries its
// writing says so in words that name the program.
func TestTheLogSaysTheWritingIsInsideTheProgram(t *testing.T) {
	// arrange
	files := carried("title: The Inside One\nposts: posts\n", map[string]string{
		"mine.md": "---\ndate: 2026-01-02\n---\n\n# Mine\n\n# Sentence\n\nA line.\n",
	})
	t.Chdir(t.TempDir())
	var logged bytes.Buffer
	w := &work{
		cmd:     &commandLine{name: "serve", values: map[string]string{}},
		bundled: files,
		err:     &logged,
	}
	w.setupLog()

	// act
	if _, err := w.site(false); err != nil {
		t.Fatal(err)
	}

	// assert
	if !strings.Contains(logged.String(), "the posts come from inside the program") {
		t.Errorf("the log does not say where the writing came from: %q", logged.String())
	}
}

// A program that carries its settings is the same site in every folder: the
// settings inside it come before the file in the folder it runs in.
func TestTheSettingsInsideTheProgramComeBeforeTheWorkingFolder(t *testing.T) {
	// arrange
	working := t.TempDir()
	write(t, filepath.Join(working, settingsName), "title: The Working One\n")
	files := carried("title: The Inside One\nposts: posts\n", map[string]string{
		"mine.md": "---\ndate: 2026-01-02\n---\n\n# Mine\n\n# Sentence\n\nA line.\n",
	})
	t.Chdir(working)
	w := &work{cmd: &commandLine{name: "serve", values: map[string]string{}}, bundled: files}

	// act
	set, err := w.settings()

	// assert
	if err != nil {
		t.Fatal(err)
	}
	if set.file.Title != "The Inside One" {
		t.Errorf("the title is %q, want the one inside the program", set.file.Title)
	}
	if set.from != "the settings inside the program" {
		t.Errorf("the settings came from %q, want the ones inside the program", set.from)
	}
}

// The settings that are named on the command line come first of all, so that
// a writer can replace the settings of a bundle on purpose.
func TestTheNamedSettingsComeBeforeTheOnesInsideTheProgram(t *testing.T) {
	// arrange
	named := filepath.Join(t.TempDir(), "mine.yml")
	write(t, named, "title: The Named One\n")
	files := carried("title: The Inside One\nposts: posts\n", map[string]string{
		"mine.md": "---\ndate: 2026-01-02\n---\n\n# Mine\n\n# Sentence\n\nA line.\n",
	})
	t.Chdir(t.TempDir())
	w := &work{
		cmd:     &commandLine{name: "serve", values: map[string]string{"config": named}},
		bundled: files,
	}

	// act
	set, err := w.settings()

	// assert
	if err != nil {
		t.Fatal(err)
	}
	if set.file.Title != "The Named One" {
		t.Errorf("the title is %q, want the one that was named", set.file.Title)
	}
}

// The picture on the tab travels inside the program: it is put inside, and
// the settings that go inside name it there. A program that carries it shows
// it at its address, in a folder that holds nothing at all.
func TestTheBundleCarriesThePictureOnTheTab(t *testing.T) {
	// arrange
	const icon = `<svg xmlns="http://www.w3.org/2000/svg"><circle r="7"/></svg>`
	site := t.TempDir()
	write(t, filepath.Join(site, settingsName), "title: The Inside One\nfavicon: icon.svg\n")
	write(t, filepath.Join(site, "icon.svg"), icon)
	var touch bytes.Buffer
	if err := png.Encode(&touch, image.NewGray(image.Rect(0, 0, 192, 192))); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(site, "apple-touch-icon.png"), touch.String())
	write(t, filepath.Join(site, "mine.md"),
		"---\ndate: 2026-01-02\n---\n\n# Mine\n\n# Sentence\n\nA line.\n")
	out := filepath.Join(t.TempDir(), "bundle")
	t.Chdir(site)

	// act
	var stdout, stderr bytes.Buffer
	code := run([]string{"bundle", ".", "-o", out}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("the code is %d, want 0 (the error stream said: %s)", code, stderr.String())
	}

	// assert
	// the picture is inside, and the settings inside name it there
	files, ok, err := bundle.Open(out)
	if err != nil {
		t.Fatal(err)
	}
	if !ok {
		t.Fatal("the bundle carries nothing")
	}
	picture, err := fs.ReadFile(files, bundle.Root+"/favicon.svg")
	if err != nil {
		t.Fatalf("the picture is not inside the bundle: %v", err)
	}
	if string(picture) != icon {
		t.Errorf("the picture inside is %q, want the one of the writer", picture)
	}
	raw, err := fs.ReadFile(files, bundle.Root+"/"+settingsName)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), "favicon: favicon.svg") {
		t.Errorf("the settings inside do not name the picture inside: %q", raw)
	}

	// and the site made from the bundle shows the picture at its address
	made, err := blog.New(blog.Config{
		Content:       content.NewFS(files, bundle.Root),
		Templates:     fs.FS(templateFiles),
		Static:        fs.FS(staticFiles),
		Favicon:       "favicon.svg",
		FaviconSource: content.NewFS(files, bundle.Root),
	})
	if err != nil {
		t.Fatal(err)
	}
	ln, err := made.Listen("127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go made.ServeOn(ln)
	if fetch(t, "http://"+ln.Addr().String()+"/apple-touch-icon.png") != touch.String() {
		t.Error("the bundled site did not serve the original touch icon")
	}
	got := fetch(t, "http://"+ln.Addr().String()+"/favicon.svg")
	if got != icon {
		t.Errorf("the picture at the address is %q, want the one of the writer", got)
	}
}

// A picture that is not there is a mistake, and the bundle says which one.
func TestTheBundleRefusesAMissingPicture(t *testing.T) {
	// arrange
	site := t.TempDir()
	write(t, filepath.Join(site, settingsName), "title: The Inside One\nfavicon: missing.svg\n")
	write(t, filepath.Join(site, "mine.md"),
		"---\ndate: 2026-01-02\n---\n\n# Mine\n\n# Sentence\n\nA line.\n")
	out := filepath.Join(t.TempDir(), "bundle")
	t.Chdir(site)

	// act
	var stdout, stderr bytes.Buffer
	code := run([]string{"bundle", ".", "-o", out}, &stdout, &stderr)

	// assert
	if code != 1 {
		t.Fatalf("the code is %d, want 1 (the error stream said: %s)", code, stderr.String())
	}
	if !strings.Contains(stderr.String(), "missing.svg") {
		t.Errorf("the message does not name the picture: %q", stderr.String())
	}
	if _, err := os.Stat(out); err == nil {
		t.Error("the bundle was written even though the picture was not there")
	}
}

// A picture that is not the kind its name promises is refused when the bundle
// is made: the program reads the picture back from inside and would refuse
// every command, so no program is written.
func TestTheBundleRefusesAPictureThatIsNotWhatItsNamePromises(t *testing.T) {
	for _, name := range []string{"icon.svg", "icon.png", "icon.ico"} {
		t.Run(name, func(t *testing.T) {
			// arrange
			site := t.TempDir()
			write(t, filepath.Join(site, settingsName), "title: T\nfavicon: "+name+"\n")
			write(t, filepath.Join(site, name), "this is plain text and not a picture")
			write(t, filepath.Join(site, "mine.md"),
				"---\ndate: 2026-01-02\n---\n\n# Mine\n\n# Sentence\n\nA line.\n")
			out := filepath.Join(t.TempDir(), "bundle")
			t.Chdir(site)

			// act
			var stdout, stderr bytes.Buffer
			code := run([]string{"bundle", ".", "-o", out}, &stdout, &stderr)

			// assert
			if code != 1 {
				t.Fatalf("the code is %d, want 1 (the error stream said: %s)", code, stderr.String())
			}
			if !strings.Contains(stderr.String(), name) || !strings.Contains(stderr.String(), "does not read as") {
				t.Errorf("the message does not name the picture and the fault: %q", stderr.String())
			}
			if _, err := os.Stat(out); err == nil {
				t.Error("the bundle was written even though the picture is not what its name promises")
			}
		})
	}
}

// Each kind of picture comes out of the bundle as the same bytes with the
// type of its kind, read from inside the bundle and not from the disk. The
// finished program is run the same way, and again after a rebundle, by the
// smoke test.
func TestThePictureInsideABundleIsTheSameBytesAndTypeAsOnTheDisk(t *testing.T) {
	cases := []struct{ file, typ, body string }{
		{"icon.svg", "image/svg+xml", `<svg xmlns="http://www.w3.org/2000/svg"><circle r="7"/></svg>`},
		{"icon.png", "image/png", "\x89PNG\r\n\x1a\nthe picture"},
		{"icon.ico", "image/x-icon", "\x00\x00\x01\x00the picture"},
	}
	for _, c := range cases {
		t.Run(c.file, func(t *testing.T) {
			// arrange
			site := t.TempDir()
			write(t, filepath.Join(site, settingsName), "title: T\nfavicon: "+c.file+"\n")
			write(t, filepath.Join(site, c.file), c.body)
			write(t, filepath.Join(site, "mine.md"),
				"---\ndate: 2026-01-02\n---\n\n# Mine\n\n# Sentence\n\nA line.\n")
			first := filepath.Join(t.TempDir(), "bundle")
			t.Chdir(site)

			// act
			var stdout, stderr bytes.Buffer
			if code := run([]string{"bundle", ".", "-o", first}, &stdout, &stderr); code != 0 {
				t.Fatalf("the code is %d, want 0 (%s)", code, stderr.String())
			}

			// assert
			files, ok, err := bundle.Open(first)
			if err != nil || !ok {
				t.Fatalf("the bundle does not open: %v %v", ok, err)
			}
			name := "favicon" + filepath.Ext(c.file)
			got, err := fs.ReadFile(files, bundle.Root+"/"+name)
			if err != nil {
				t.Fatalf("the picture is not inside: %v", err)
			}
			if string(got) != c.body {
				t.Errorf("the bytes inside are %q, want the ones on the disk", got)
			}
			raw, err := fs.ReadFile(files, bundle.Root+"/"+settingsName)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(string(raw), "favicon: "+name) {
				t.Errorf("the settings inside do not name the picture inside: %q", raw)
			}
			made, err := blog.New(blog.Config{
				Content:       content.NewFS(files, bundle.Root),
				Templates:     fs.FS(templateFiles),
				Static:        fs.FS(staticFiles),
				Favicon:       name,
				FaviconSource: content.NewFS(files, bundle.Root),
			})
			if err != nil {
				t.Fatal(err)
			}
			ln, err := made.Listen("127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = ln.Close() }()
			go func() { _ = made.ServeOn(ln) }()
			resp, err := http.Get("http://" + ln.Addr().String() + "/" + name)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = resp.Body.Close() }()
			body, _ := io.ReadAll(resp.Body)
			if string(body) != c.body {
				t.Errorf("the bytes at the address are %q, want the ones on the disk", body)
			}
			if resp.Header.Get("Content-Type") != c.typ {
				t.Errorf("the type at the address is %q, want %q", resp.Header.Get("Content-Type"), c.typ)
			}
		})
	}
}

// undatedFolder makes a folder of three posts: two with no date of their own
// and one with a date. The names run a, b, c, but the dates do not: the newest
// is b, then c, then a, so the order by name is not the order by date.
func undatedFolder(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	body := func(title string) string {
		return "# " + title + "\n\n# Sentence\n\nA line.\n"
	}
	write(t, filepath.Join(dir, "a-first.md"), body("First"))
	write(t, filepath.Join(dir, "b-second.md"), body("Second"))
	write(t, filepath.Join(dir, "c-dated.md"), "---\ndate: 2026-04-10\n---\n\n"+body("Dated"))
	for name, day := range map[string]time.Time{
		"a-first.md":  time.Date(2026, 3, 5, 12, 0, 0, 0, time.UTC),
		"b-second.md": time.Date(2026, 5, 20, 12, 0, 0, 0, time.UTC),
	} {
		if err := os.Chtimes(filepath.Join(dir, name), day, day); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// siteFrom writes the static site of a set of content and gives the index
// page and the three post pages.
func siteFrom(t *testing.T, src content.Source) map[string]string {
	t.Helper()
	made, err := blog.New(blog.Config{
		Content:   src,
		Templates: fs.FS(templateFiles),
		Static:    fs.FS(staticFiles),
	})
	if err != nil {
		t.Fatal(err)
	}
	out := t.TempDir()
	if _, err := made.ExportWith(out, false); err != nil {
		t.Fatal(err)
	}
	pages := map[string]string{}
	for _, name := range []string{
		"index.html",
		filepath.Join("post", "a-first", "index.html"),
		filepath.Join("post", "b-second", "index.html"),
		filepath.Join("post", "c-dated", "index.html"),
	} {
		raw, err := os.ReadFile(filepath.Join(out, name))
		if err != nil {
			t.Fatal(err)
		}
		pages[name] = string(raw)
	}
	return pages
}

// A post with no date of its own is dated by the time of its file. The date
// and the place on the index must be the same read from the folder, from a
// bundle of the folder and from a bundle of that bundle.
func TestUndatedPostsKeepTheirFileTimeInsideTheBundle(t *testing.T) {
	// arrange
	folder := undatedFolder(t)
	exe := filepath.Join(t.TempDir(), "program")
	write(t, exe, "the program itself\n")
	first := filepath.Join(t.TempDir(), "first")
	second := filepath.Join(t.TempDir(), "second")

	// act
	disk := siteFrom(t, content.NewDir(folder))
	if _, err := bundle.WriteWith(exe, first, folder, nil); err != nil {
		t.Fatal(err)
	}
	files, ok, err := bundle.Open(first)
	if err != nil || !ok {
		t.Fatalf("the bundle does not open: %v %v", ok, err)
	}
	bundled := siteFrom(t, content.NewFS(files, bundle.Root))
	// a bundle of the bundle: the posts come out into a folder and go in again
	again := t.TempDir()
	if err := copyOut(files, bundle.Root, again); err != nil {
		t.Fatal(err)
	}
	if _, err := bundle.WriteWith(exe, second, again, nil); err != nil {
		t.Fatal(err)
	}
	files2, ok, err := bundle.Open(second)
	if err != nil || !ok {
		t.Fatalf("the second bundle does not open: %v %v", ok, err)
	}
	rebundled := siteFrom(t, content.NewFS(files2, bundle.Root))

	// assert: the dates are the ones of the files, and the index runs by date
	for name, want := range map[string]string{
		filepath.Join("post", "a-first", "index.html"):  "5 Mar 2026",
		filepath.Join("post", "b-second", "index.html"): "20 May 2026",
		filepath.Join("post", "c-dated", "index.html"):  "10 Apr 2026",
	} {
		if !strings.Contains(disk[name], want) {
			t.Fatalf("the folder page %s does not show %q", name, want)
		}
	}
	index := disk["index.html"]
	b, c, a := strings.Index(index, "b-second"), strings.Index(index, "c-dated"), strings.Index(index, "a-first")
	if b < 0 || c < 0 || a < 0 || (b >= c || c >= a) {
		t.Fatalf("the index of the folder is not in order of date: b=%d c=%d a=%d", b, c, a)
	}
	for label, got := range map[string]map[string]string{"bundle": bundled, "bundle of a bundle": rebundled} {
		for name, want := range disk {
			if got[name] != want {
				t.Errorf("%s: %s is not the page the folder gives", label, name)
			}
		}
	}
}

func TestBundledAbsoluteURLs(t *testing.T) {
	t.Setenv("BAUMKUCHEN_POSTS", "")
	dir := t.TempDir()
	write(t, filepath.Join(dir, settingsName), "url: https://example.com/\nbase: blog/\nlinks: slash\n")
	write(t, filepath.Join(dir, "x.md"), "# X\n\n# Sentence\n\nA line.\n")
	out := filepath.Join(t.TempDir(), "bundle")
	var stderr bytes.Buffer
	if run([]string{"bundle", dir, "-o", out}, io.Discard, &stderr) != 0 {
		t.Fatal(stderr.String())
	}
	files, ok, err := bundle.Open(out)
	if err != nil || !ok {
		t.Fatalf("open bundle: ok=%v, err=%v", ok, err)
	}
	for _, c := range []struct {
		args       []string
		path, want string
	}{
		{[]string{"build"}, "/", "https://example.com/blog/"},
		{[]string{"build"}, blog.PostPath("x"), "https://example.com/blog/post/x/"},
		{[]string{"build"}, blog.PostPath("a #?é"), "https://example.com/blog/post/a%20%23%3F%C3%A9/"},
		{[]string{"build"}, blog.TagPath("a/b"), "https://example.com/blog/tag/a%2Fb/"},
		{[]string{"build"}, "/media/x", "https://example.com/blog/media/x"},
		{[]string{"build", "--links", "bare"}, "/post/x", "https://example.com/blog/post/x"},
		{[]string{"serve"}, "/post/x", "https://example.com/blog/post/x/"},
		{[]string{"serve", "--url", "http://localhost:8080/"}, "/post/x", "http://localhost:8080/blog/post/x/"},
		{[]string{"build", "--url", "https://other.example"}, "/post/x", "https://other.example/blog/post/x/"},
		{[]string{"build", "--url="}, "/post/x", ""},
	} {
		cmd, err := readArgs(c.args)
		if err != nil {
			t.Fatal(err)
		}
		w := &work{cmd: cmd, bundled: files}
		site, err := w.site(false)
		if err != nil {
			t.Fatal(err)
		}
		if got := site.AbsoluteURL(c.path); got != c.want {
			t.Errorf("%v %s: got %q, want %q", c.args, c.path, got, c.want)
		}
		if cmd.name == "serve" {
			ln, err := site.Listen("127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			defer ln.Close()
			go site.ServeOn(ln)
			page := fetch(t, "http://"+ln.Addr().String()+c.path)
			if !strings.Contains(page, `<link rel="canonical" href="`+c.want+`">`) {
				t.Errorf("%v %s: missing canonical URL %q", c.args, c.path, c.want)
			}
		}
	}
}

func TestInvalidSiteURL(t *testing.T) {
	for _, value := range []string{
		"example.com", "ftp://example.com", "https://", "https://:80", "https://example.com:65536",
		"https://example.com/blog", "https://example.com//", "https://user@example.com",
		"https://example.com?q", "https://example.com#part", "https://example.com?", "https://example.com#",
	} {
		_, err := blog.Load([]byte("url: '" + value + "'\n"))
		if err == nil || !strings.Contains(err.Error(), "url") || !strings.Contains(err.Error(), "base") {
			t.Errorf("url %q: got %v, want an error naming url and base", value, err)
		}
	}
	for _, name := range []string{"serve", "build"} {
		cmd, err := readArgs([]string{name, "--url", "https://example.com/blog"})
		if err != nil {
			t.Fatal(err)
		}
		w := &work{cmd: cmd, bundled: carried("", nil)}
		if _, err := w.site(false); err == nil || !strings.Contains(err.Error(), "url") {
			t.Errorf("%s --url: got %v, want a url error", name, err)
		}
	}
}

// A bundle that turns llms on without a public address would fail at start,
// so it is refused when it is made and nothing is written.
func TestTheBundleRefusesLLMSWithoutURL(t *testing.T) {
	// arrange
	site := t.TempDir()
	write(t, filepath.Join(site, settingsName), "llms: true\n")
	write(t, filepath.Join(site, "mine.md"),
		"---\ndate: 2026-01-02\n---\n\n# Mine\n\n# Sentence\n\nA line.\n")
	out := filepath.Join(t.TempDir(), "bundle")
	t.Chdir(site)

	// act
	var stdout, stderr bytes.Buffer
	code := run([]string{"bundle", ".", "-o", out}, &stdout, &stderr)

	// assert
	if code != 1 {
		t.Fatalf("the code is %d, want 1 (the error stream said: %s)", code, stderr.String())
	}
	if !strings.Contains(stderr.String(), "llms") || !strings.Contains(stderr.String(), "url") {
		t.Errorf("the message does not name both settings: %q", stderr.String())
	}
	if _, err := os.Stat(out); err == nil {
		t.Error("the bundle was written")
	}
}

// With a url the bundled site starts with its own settings.
func TestTheBundleAcceptsLLMSWithURL(t *testing.T) {
	// arrange
	site := t.TempDir()
	write(t, filepath.Join(site, settingsName), "llms: true\nurl: https://example.com\n")
	write(t, filepath.Join(site, "mine.md"),
		"---\ndate: 2026-01-02\n---\n\n# Mine\n\n# Sentence\n\nA line.\n")
	out := filepath.Join(t.TempDir(), "bundle")
	t.Chdir(site)

	// act
	var stdout, stderr bytes.Buffer
	code := run([]string{"bundle", ".", "-o", out}, &stdout, &stderr)

	// assert
	if code != 0 {
		t.Fatalf("the code is %d, want 0 (the error stream said: %s)", code, stderr.String())
	}
	if _, err := os.Stat(out); err != nil {
		t.Errorf("the bundle was not written: %v", err)
	}
	files, ok, err := bundle.Open(out)
	if err != nil || !ok {
		t.Fatalf("open bundle: ok=%v, err=%v", ok, err)
	}
	t.Chdir(t.TempDir())
	w := &work{cmd: &commandLine{name: "serve", values: map[string]string{}}, bundled: files}
	if _, err := w.site(false); err != nil {
		t.Fatalf("the embedded settings cannot start a site: %v", err)
	}
	if !w.set.inside {
		t.Fatalf("the settings came from %q, want the ones inside the program", w.set.from)
	}
	if !w.set.file.LLMS || w.set.file.URL != "https://example.com" {
		t.Errorf("the bundled settings have llms=%v and url=%q", w.set.file.LLMS, w.set.file.URL)
	}
}
