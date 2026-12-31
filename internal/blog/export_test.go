package blog

import (
	"github.com/wusher/baumkuchen/internal/content"
	"html"
	"html/template"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// The build writes the URLs the server answers on, and leaves the drafts out.
func TestExportWritesTheSite(t *testing.T) {
	// arrange
	site, _ := siteWithPosts(t)
	out := t.TempDir()

	// act
	n, err := site.Export(out)

	// assert
	if err != nil {
		t.Fatal(err)
	}
	if n < 6 {
		t.Errorf("wrote %d files, want at least 6", n)
	}
	for _, want := range []string{
		"index.html",
		"404.html",
		filepath.Join("post", "open", "index.html"),
		filepath.Join("post", "about", "index.html"),
		filepath.Join("static", "style.css"),
		filepath.Join("static", "app.js"),
		filepath.Join("media", "pic.jpg"),
	} {
		if _, err := os.Stat(filepath.Join(out, want)); err != nil {
			t.Errorf("%s is missing from the build", want)
		}
	}
	if _, err := os.Stat(filepath.Join(out, "post", "hidden", "index.html")); err == nil {
		t.Error("a draft reached the build")
	}
	if _, err := os.Stat(filepath.Join(out, "post", "notes", "index.html")); err == nil {
		t.Error("a file with no depth reached the build")
	}

	index := readFile(t, filepath.Join(out, "index.html"))
	if strings.Contains(index, "Hidden") {
		t.Error("a draft is named on the built index")
	}
	if !strings.Contains(index, "Open") {
		t.Error("the post is not on the built index")
	}
	if !strings.Contains(index, `href="/post/open"`) {
		t.Error("the built index must link the way the server does")
	}
}

// A site with no pictures builds without complaint, and makes no empty folder.
func TestExportWithNoImagesFolder(t *testing.T) {
	// arrange
	dir := t.TempDir()
	postFile(t, dir, "one.md", "---\ndate: 2026-01-01\n---\n", "One")
	site := testSite(t, dir)
	out := t.TempDir()

	// act
	n, err := site.Export(out)

	// assert
	if err != nil {
		t.Fatalf("a site with no images folder must still build: %v", err)
	}
	if n < 4 {
		t.Errorf("wrote %d files, want at least 4", n)
	}
	if _, err := os.Stat(filepath.Join(out, "media")); err == nil {
		t.Error("a media folder was made with nothing to put in it")
	}
}

// The build says so when it cannot write, instead of half finishing.
func TestExportRefusesAPathItCannotMake(t *testing.T) {
	// arrange
	site, _ := siteWithPosts(t)
	blocked := filepath.Join(t.TempDir(), "in-the-way")
	if err := os.WriteFile(blocked, []byte("not a folder"), 0o644); err != nil {
		t.Fatal(err)
	}

	// act
	_, err := site.Export(blocked)

	// assert
	if err == nil {
		t.Error("writing into a file must give an error")
	}
}

// A picture in a folder of its own is copied with the folder it lives in.
func TestExportCopiesPicturesInFolders(t *testing.T) {
	// arrange
	dir := t.TempDir()
	postFile(t, dir, "one.md", "---\ndate: 2026-01-01\n---\n", "One")
	if err := os.MkdirAll(filepath.Join(dir, "images", "deeper"), 0o755); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(dir, "images", "deeper"), "pic.jpg", "not really a picture")
	site := testSite(t, dir)
	out := t.TempDir()

	// act
	if _, err := site.Export(out); err != nil {
		t.Fatal(err)
	}

	// assert
	if _, err := os.Stat(filepath.Join(out, "media", "deeper", "pic.jpg")); err != nil {
		t.Errorf("the picture in the folder was not copied: %v", err)
	}
}

// A hidden folder in the images folder is not published.
func TestExportLeavesHiddenPictureFoldersOut(t *testing.T) {
	// arrange
	dir := t.TempDir()
	postFile(t, dir, "one.md", "---\ndate: 2026-01-01\n---\n", "One")
	if err := os.MkdirAll(filepath.Join(dir, "images", ".trash"), 0o755); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(dir, "images", ".trash"), "old.jpg", "not really a picture")
	write(t, filepath.Join(dir, "images"), "pic.jpg", "not really a picture")
	site := testSite(t, dir)
	out := t.TempDir()

	// act
	if _, err := site.Export(out); err != nil {
		t.Fatal(err)
	}

	// assert
	if _, err := os.Stat(filepath.Join(out, "media", "pic.jpg")); err != nil {
		t.Errorf("the picture was not copied: %v", err)
	}
	if _, err := os.Stat(filepath.Join(out, "media", ".trash", "old.jpg")); err == nil {
		t.Error("a picture in a hidden folder reached the build")
	}
}

// A build with the drafts in it keeps them.
func TestExportWithDrafts(t *testing.T) {
	// arrange
	site, _ := siteWithPosts(t)
	out := t.TempDir()

	// act
	if _, err := site.ExportWith(out, true); err != nil {
		t.Fatal(err)
	}

	// assert
	if _, err := os.Stat(filepath.Join(out, "post", "hidden", "index.html")); err != nil {
		t.Errorf("the draft did not reach the build: %v", err)
	}
}

// The clean removes the files of an earlier build, and leaves the rest of the
// folder alone.
func TestCleanBuild(t *testing.T) {
	// arrange
	dir := t.TempDir()
	site, _ := siteWithPosts(t)
	if _, err := site.Export(dir); err != nil {
		t.Fatal(err)
	}
	write(t, dir, "notes.txt", "a file of the writer's own")

	// act
	err := CleanBuild(dir)

	// assert
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "index.html")); err == nil {
		t.Error("the index of the earlier build is still there")
	}
	if _, err := os.Stat(filepath.Join(dir, "notes.txt")); err != nil {
		t.Error("the clean took a file that was not the build's")
	}
}

// A folder that holds files but no manifest is not a build, and is not
// emptied.
func TestCleanBuildRefusesAFolderThatIsNotABuild(t *testing.T) {
	// arrange
	dir := t.TempDir()
	write(t, dir, "something.txt", "not a build")

	// act
	err := CleanBuild(dir)

	// assert
	if err == nil {
		t.Fatal("the clean must refuse a folder that is not a build")
	}
	if _, statErr := os.Stat(filepath.Join(dir, "something.txt")); statErr != nil {
		t.Error("the file was removed even though the clean refused")
	}
}

// A folder that is not there has nothing to clean, and an empty one is
// already clean.
func TestCleanBuildOnAFolderThatIsNotThere(t *testing.T) {
	// arrange
	dir := filepath.Join(t.TempDir(), "no-such-folder")

	// act + assert
	if err := CleanBuild(dir); err != nil {
		t.Errorf("a folder that is not there must not be a fault: %v", err)
	}
	if err := CleanBuild(t.TempDir()); err != nil {
		t.Errorf("an empty folder must not be a fault: %v", err)
	}
}

// The index draws its one line only when there are two groups to separate.
func TestIndexRuleNeedsBothGroups(t *testing.T) {
	// arrange
	cases := []struct {
		name     string
		files    map[string]string
		wantRule bool
	}{
		{"a page and a post", map[string]string{
			"about.md": "---\ndate: 2026-01-01\npinned: true\n---\n",
			"one.md":   "---\ndate: 2026-02-01\n---\n"}, true},
		{"pages only", map[string]string{
			"about.md": "---\ndate: 2026-01-01\npinned: true\n---\n"}, false},
		{"posts only", map[string]string{
			"one.md": "---\ndate: 2026-02-01\n---\n"}, false},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			for name, front := range c.files {
				postFile(t, dir, name, front, strings.TrimSuffix(name, ".md"))
			}
			site := testSite(t, dir)
			out := t.TempDir()

			// act
			if _, err := site.Export(out); err != nil {
				t.Fatal(err)
			}
			index := readFile(t, filepath.Join(out, "index.html"))

			// assert
			got := strings.Contains(index, `<hr class="split">`)
			if got != c.wantRule {
				t.Errorf("rule drawn = %v, want %v", got, c.wantRule)
			}
			if c.wantRule {
				i := strings.Index(index, `<hr class="split">`)
				if strings.Index(index, ">about<") > i {
					t.Error("the pinned page is under the line")
				}
				if strings.Index(index, ">one<") < i {
					t.Error("the post is above the line")
				}
			}
		})
	}
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// A site published in a folder gets that folder in front of every link it
// wrote, and in front of nothing else.
func TestBasePath(t *testing.T) {
	// arrange
	page := []byte(`<a href="/">home</a> <link href="/static/style.css">` +
		`<img src="/media/x.jpg"> <a href="https://example.com/x">out</a>` +
		` <a href="//cdn.example.com/y">other host</a> <a href="/post/one">a post</a>`)

	// act
	got := string(withBase(page, "/baumkuchen"))
	untouched := string(withBase(page, ""))

	// assert
	for _, want := range []string{
		`href="/baumkuchen/"`,
		`href="/baumkuchen/static/style.css"`,
		`src="/baumkuchen/media/x.jpg"`,
		`href="/baumkuchen/post/one"`,
		`href="https://example.com/x"`, // a scheme is left alone
		`href="//cdn.example.com/y"`,   // another host is left alone
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %s from\n%s", want, got)
		}
	}
	if strings.Contains(got, "/baumkuchen/baumkuchen") || strings.Contains(got, `="//baumkuchen`) {
		t.Errorf("the folder was written twice or oddly:\n%s", got)
	}
	if untouched != string(page) {
		t.Error("with no folder given, the page must come back as it was")
	}
}

// A link in the HTML an author wrote is rewritten whatever its quotes,
// spacing or case, and only a link: protocol-relative addresses and text that
// merely looks like a link stay as they are.
func TestBasePathAuthorHTML(t *testing.T) {
	// arrange
	page := []byte(`<a href='/single'>a</a> <a href = "/spaced">b</a> <a href=/bare>c</a>` +
		` <A HREF="/upper">d</A> <IMG SRC='/media/x.png'> <a` + "\n" + `href="/newline">e</a>` +
		` <a href=/>root</a> <a href='/'>root2</a> <a data-x="1" href="/after-attr">f</a>` +
		` <a href="//cdn.example.com/p">g</a> <a href='//cdn.example.com/q'>h</a>` +
		` <a href=//cdn.example.com/r>i</a> <a href="/\\evil.example.com">j</a>` +
		` <a href="https://example.com/s">k</a> <a href="rel/ative">l</a>` +
		` <img data-src="/lazy.png"> <a title="see href=&quot;/x&quot;" href="/t">m</a>` +
		` <p>write href="/text" or src='/text2' in a link</p>` +
		` <code>&lt;a href="/code"&gt;</code> <!-- <a href="/comment"> -->` +
		` <script>var a = '<a href="/script">';</script><style>a[href="/css"]{}</style>` +
		` <a href="/last">z</a>`)

	// act
	got := string(withBase(page, "/demo"))

	// assert
	for _, want := range []string{
		`href='/demo/single'`, `href = "/demo/spaced"`, `href=/demo/bare`,
		`HREF="/demo/upper"`, `SRC='/demo/media/x.png'`, `href="/demo/newline"`,
		`href=/demo/>root`, `href='/demo/'>root2`, `href="/demo/after-attr"`,
		`href="//cdn.example.com/p"`, `href='//cdn.example.com/q'`,
		`href=//cdn.example.com/r`, `href="/\\evil.example.com"`,
		`href="https://example.com/s"`, `href="rel/ative"`,
		`data-src="/demo/lazy.png"`, `href="/demo/t"`,
		`title="see href=&quot;/x&quot;"`,
		`write href="/text" or src='/text2' in a link`,
		`&lt;a href="/code"&gt;`, `<!-- <a href="/comment"> -->`,
		`'<a href="/script">'`, `a[href="/css"]{}`, `href="/demo/last"`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %s from\n%s", want, got)
		}
	}
	if strings.Contains(got, "/demo/demo") {
		t.Errorf("the folder was written twice:\n%s", got)
	}
	if again := string(withBase([]byte(got), "")); again != got {
		t.Error("with no folder given, the page must come back as it was")
	}
}

func TestReviewMediaEntities(t *testing.T) {
	in := `<img srcset="/media/a.jpg 1x,&#32;/media/b.jpg 2x" data-src="&#47;media/c.jpg"><video poster="/&#47;cdn.example/p.jpg"></video>`
	want := `<img srcset="/blog/media/a.jpg 1x, /blog/media/b.jpg 2x" data-src="/blog/media/c.jpg"><video poster="//cdn.example/p.jpg"></video>`
	if got := html.UnescapeString(string(withLinks([]byte(in), "/blog", false))); got != want {
		t.Errorf("got %s, want %s", got, want)
	}

	in += `<img srcset='/first&comma;&#32;&sol;a?x=1&amp;y=2 1x&comma;&Tab;&#x2f;b 2x' src="/&bsol;cdn.example/a"><video poster=&#32;&sol;p></video>`
	raw := `<img srcset="/blog/media/a.jpg 1x,&#32;/blog/media/b.jpg 2x" data-src="/blog&#47;media/c.jpg"><video poster="/&#47;cdn.example/p.jpg"></video>` +
		`<img srcset='/blog/first&comma;&#32;/blog&sol;a?x=1&amp;y=2 1x&comma;&Tab;/blog&#x2f;b 2x' src="/&bsol;cdn.example/a"><video poster=&#32;/blog&sol;p></video>`
	for _, slash := range []bool{false, true} {
		if got := string(withLinks([]byte(in), "/blog", slash)); got != raw {
			t.Errorf("slash %t: got %s, want %s", slash, got, raw)
		}
		if got := string(withLinks([]byte(in), "", slash)); got != in {
			t.Errorf("slash %t: empty base changed markup to %s", slash, got)
		}
	}
}

func TestReviewNetworkPoster(t *testing.T) {
	for _, slash := range []bool{false, true} {
		in := `<video poster="&#47;&Tab;/cdn.example/p.jpg"></video>`
		if got := string(withLinks([]byte(in), "/blog", slash)); got != in {
			t.Errorf("slash=%t: got %s, want %s", slash, got, in)
		}
		for _, gap := range []string{"\t", "\n", "\r", "&Tab;", "&NewLine;", "&#13;", "\r&Tab;&#10;"} {
			for _, sep := range []string{"/", `\`, "&sol;", "&bsol;"} {
				in := `<video poster="/` + gap + sep + `cdn.example/p.jpg"></video>`
				if got := string(withLinks([]byte(in), "/blog", slash)); got != in {
					t.Errorf("slash=%t: got %q, want %q", slash, got, in)
				}
			}
		}
		in = `<video poster="/&Tab;media/p.jpg"></video><img data-src="/ /local.jpg" srcset="/&Tab;1x, /b.jpg 2x">`
		want := `<video poster="/blog/&Tab;media/p.jpg"></video><img data-src="/blog/ /local.jpg" srcset="/blog/&Tab;1x, /blog/b.jpg 2x">`
		if got := string(withLinks([]byte(in), "/blog", slash)); got != want {
			t.Errorf("slash=%t: got %s, want %s", slash, got, want)
		}
	}
}

func TestReviewNumericTab(t *testing.T) {
	for _, slash := range []bool{false, true} {
		for _, in := range []string{
			`<video poster="&#47;&#9/cdn.example/p.jpg"></video>`,
			`<video poster="&#47;&#9\cdn.example/p.jpg"></video>`,
		} {
			if got := string(withLinks([]byte(in), "/blog", slash)); got != in {
				t.Errorf("slash=%v got %s want %s", slash, got, in)
			}
		}
		in := `<img data-src="&#9/local.jpg" srcset="/a.jpg,&#9/b.jpg 2x,&#9/c.jpg 3x">`
		want := `<img data-src="&#9/blog/local.jpg" srcset="/blog/a.jpg,&#9/blog/b.jpg 2x,&#9/blog/c.jpg 3x">`
		if got := string(withLinks([]byte(in), "/blog", slash)); got != want {
			t.Errorf("slash=%v got %s want %s", slash, got, want)
		}
	}
}

// The folder is tidied, whatever shape it arrives in.
func TestCleanBase(t *testing.T) {
	// arrange
	cases := map[string]string{
		"/baumkuchen":  "/baumkuchen",
		"baumkuchen":   "/baumkuchen",
		"/baumkuchen/": "/baumkuchen",
		" /blog/ ":     "/blog",
		"/":            "",
		"":             "",
		"my notes":     "/my%20notes",
		"/café/":       "/caf%C3%A9",
		"100%":         "/100%25",
		"/my%20notes/": "/my%20notes",
		"/a b/c%2Fd":   "/a%20b/c%2Fd",
		"/a&b":         "/a%26b",
	}

	for in, want := range cases {
		t.Run(in, func(t *testing.T) {
			// act
			got := cleanBase(in)

			// assert
			if got != want {
				t.Errorf("cleanBase(%q) = %q, want %q", in, got, want)
			}
		})
	}
}

// The whole build carries the folder, and the pages still find each other.
func TestExportUnderAFolder(t *testing.T) {
	// arrange
	dir := t.TempDir()
	postFile(t, dir, "one.md", "---\ndate: 2026-01-01\n---\n", "One")
	root := os.DirFS("../..")
	site, err := New(Config{Content: content.NewDir(dir), Templates: root, Static: root, Base: "baumkuchen/"})
	if err != nil {
		t.Fatal(err)
	}
	out := t.TempDir()

	// act
	if _, err := site.Export(out); err != nil {
		t.Fatal(err)
	}
	index := readFile(t, filepath.Join(out, "index.html"))
	post := readFile(t, filepath.Join(out, "post", "one", "index.html"))

	// assert
	for _, want := range []string{`href="/baumkuchen/static/style.css?v=`, `href="/baumkuchen/post/one"`} {
		if !strings.Contains(index, want) {
			t.Errorf("the index is missing %s", want)
		}
	}
	if !strings.Contains(post, `href="/baumkuchen/"`) {
		t.Error("the post cannot find its way home")
	}
	if strings.Contains(index, `href="/static`) || strings.Contains(index, `href="/post`) {
		t.Error("a link was left at the root")
	}
}

// The HTML an author wrote inside a post is rewritten by a real export too,
// whatever its quotes, spacing or case, and its protocol-relative links stay.
func TestExportRewritesAuthorHTML(t *testing.T) {
	// arrange
	dir := t.TempDir()
	write(t, dir, "one.md", "---\ndate: 2026-01-01\n---\n\n# One\n\n# Sentence\n\n"+
		`<a href='/single'>a</a> <a href = "/spaced">b</a> <A HREF=/bare>c</A> <img SRC='/media/p.png'>`+
		` <a href="//cdn.example.com/x">d</a> <a href=//cdn.example.com/y>e</a>`+"\n\n"+
		"Write `href=\"/text\"` in a link.\n")
	root := os.DirFS("../..")
	site, err := New(Config{Content: content.NewDir(dir), Templates: root, Static: root, Base: "/demo"})
	if err != nil {
		t.Fatal(err)
	}
	out := t.TempDir()

	// act
	if _, err := site.Export(out); err != nil {
		t.Fatal(err)
	}
	post := readFile(t, filepath.Join(out, "post", "one", "index.html"))

	// assert
	for _, want := range []string{
		`href='/demo/single'`, `href = "/demo/spaced"`, `HREF=/demo/bare`,
		`SRC='/demo/media/p.png'`, `href="//cdn.example.com/x"`, `href=//cdn.example.com/y`,
		`href=&quot;/text&quot;`,
	} {
		if !strings.Contains(post, want) {
			t.Errorf("the post is missing %s in\n%s", want, post)
		}
	}
}

// slugs a file name can hold that a URL would otherwise read as something else
var awkwardSlugs = []string{"What #1?", "100% sure", "a%2Fb", "two words", "café ünï", "q?x=1#frag"}

// TestPostLinksReachTheirPostLive follows the generated href of each post to
// the post, over real HTTP, as a browser would: the path is cut at ? and #,
// then read back from its escapes.
func TestPostLinksReachTheirPostLive(t *testing.T) {
	dir := t.TempDir()
	for _, slug := range awkwardSlugs {
		postFile(t, dir, slug+".md", "---\ndate: 2026-01-01\n---\n", "T "+slug)
	}
	site := testSite(t, dir)
	srv := httptest.NewServer(site.routes())
	defer srv.Close()

	index := httpBody(t, srv.URL+"/")
	for _, slug := range awkwardSlugs {
		want := `href="` + PostPath(slug) + `"`
		if !strings.Contains(index, want) {
			t.Fatalf("index lacks %s", want)
		}
		u, err := url.Parse(srv.URL + PostPath(slug))
		if err != nil {
			t.Fatal(err)
		}
		if u.Fragment != "" || u.RawQuery != "" || u.Path != "/post/"+slug {
			t.Errorf("%q: href leaks fragment/query or double-encodes: path=%q q=%q f=%q", slug, u.Path, u.RawQuery, u.Fragment)
		}
		if body := httpBody(t, u.String()); !strings.Contains(body, "T "+template.HTMLEscapeString(slug)) {
			t.Errorf("%q: followed href did not reach the post", slug)
		}
	}
}

// TestPostLinksReachTheirPostStatic exports the site, serves the folder as a
// static host does (decoded path to file), and follows each href under a base.
func TestPostLinksReachTheirPostStatic(t *testing.T) {
	dir := t.TempDir()
	for _, slug := range awkwardSlugs {
		postFile(t, dir, slug+".md", "---\ndate: 2026-01-01\n---\n", "T "+slug)
	}
	root := os.DirFS("../..")
	site, err := New(Config{Content: content.NewDir(dir), Templates: root, Static: root, Base: "blog"})
	if err != nil {
		t.Fatal(err)
	}
	out := t.TempDir()
	if _, err := site.Export(out); err != nil {
		t.Fatal(err)
	}
	host := httptest.NewServer(staticHost(out, "/blog"))
	defer host.Close()
	index := httpBody(t, host.URL+"/blog/")
	for _, slug := range awkwardSlugs {
		want := `href="/blog` + PostPath(slug) + `"`
		if !strings.Contains(index, want) {
			t.Fatalf("exported index lacks %s", want)
		}
		if body := httpBody(t, host.URL+"/blog"+PostPath(slug)); !strings.Contains(body, "T "+template.HTMLEscapeString(slug)) {
			t.Errorf("%q: static href did not reach the exported post", slug)
		}
	}
}

func httpBody(t *testing.T, u string) string {
	t.Helper()
	res, err := http.Get(u)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	if res.StatusCode != 200 {
		t.Fatalf("GET %s: %d (final %s)", u, res.StatusCode, res.Request.URL)
	}
	return string(b)
}

// staticHost serves a folder the way a static host does: the decoded path
// names a file, and a folder answers with its index.html. (net/http's own
// file server redirects a folder with a # or ? in its name to a broken
// address, which is a fault of that server, not of the site.)
func staticHost(dir, base string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rel := strings.TrimPrefix(path.Clean(r.URL.Path), base)
		file := filepath.Join(dir, filepath.FromSlash(rel))
		if fi, err := os.Stat(file); err == nil && fi.IsDir() {
			file = filepath.Join(file, "index.html")
		}
		http.ServeFile(w, r, file)
	})
}

// draftSite builds a site with one post, "hello", written with the front
// matter given.
func draftSite(t *testing.T, posts, front string) *Site {
	t.Helper()
	postFile(t, posts, "hello.md", front, "Hello")
	return testSite(t, posts)
}

func pageExists(out, slug string) bool {
	_, err := os.Stat(filepath.Join(out, "post", slug, "index.html"))
	return err == nil
}

// A post that was published and is a draft now must not stay in the build.
func TestExportRemovesThePageOfAPostThatBecameADraft(t *testing.T) {
	// arrange
	posts, out := t.TempDir(), t.TempDir()
	if _, err := draftSite(t, posts, "---\ndate: 2026-01-02\n---\n").Export(out); err != nil {
		t.Fatal(err)
	}
	if !pageExists(out, "hello") {
		t.Fatal("the post was not published")
	}
	write(t, out, "notes.txt", "the writer's own")
	if err := os.MkdirAll(filepath.Join(out, "post", "hello"), 0o755); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(out, "post", "hello"), "extra.txt", "the writer's own, beside the page")

	// act
	_, err := draftSite(t, posts, "---\ndate: 2026-01-02\ndraft: true\n---\n").Export(out)

	// assert
	if err != nil {
		t.Fatal(err)
	}
	if pageExists(out, "hello") {
		t.Error("the page of the draft is still in the build")
	}
	for _, keep := range []string{"notes.txt", "post/hello/extra.txt", "index.html"} {
		if _, err := os.Stat(filepath.Join(out, filepath.FromSlash(keep))); err != nil {
			t.Errorf("%s was taken: %v", keep, err)
		}
	}
}

// A preview with the drafts, then a normal release, leaves no draft behind.
func TestExportRemovesTheDraftPagesOfAPreview(t *testing.T) {
	// arrange
	site, _ := siteWithPosts(t)
	out := t.TempDir()
	if _, err := site.ExportWith(out, true); err != nil {
		t.Fatal(err)
	}
	if !pageExists(out, "hidden") {
		t.Fatal("the preview did not hold the draft")
	}

	// act
	_, err := site.ExportWith(out, false)

	// assert
	if err != nil {
		t.Fatal(err)
	}
	if pageExists(out, "hidden") {
		t.Error("the draft of the preview is still in the release")
	}
	if _, err := os.Stat(filepath.Join(out, "post", "hidden")); err == nil {
		t.Error("the empty folder of the draft was left")
	}
	if !pageExists(out, "open") {
		t.Error("the published post is gone")
	}
}

// A page of a draft that the build did not write is not removed. The build is
// refused, and writes nothing.
func TestExportRefusesADraftPageItDidNotWrite(t *testing.T) {
	// arrange
	site, _ := siteWithPosts(t)
	out := t.TempDir()
	if err := os.MkdirAll(filepath.Join(out, "post", "hidden"), 0o755); err != nil {
		t.Fatal(err)
	}
	page := write(t, filepath.Join(out, "post", "hidden"), "index.html", "the writer's own")

	// act
	_, err := site.Export(out)

	// assert
	if err == nil || !strings.Contains(err.Error(), "post/hidden/index.html") ||
		!strings.Contains(err.Error(), "--clean") {
		t.Fatalf("the build was not refused with a way forward: %v", err)
	}
	if b, _ := os.ReadFile(page); string(b) != "the writer's own" {
		t.Error("the page was changed")
	}
	if _, err := os.Stat(filepath.Join(out, "index.html")); err == nil {
		t.Error("the refused build wrote files")
	}
}

// A folder name is text. A $ in it is a $, not the start of a replacement:
// /$news and /$1 reach the page exactly as written, and nothing is expanded.
func TestExportBaseWithDollarIsLiteral(t *testing.T) {
	for _, base := range []string{"/$news", "/$1"} {
		t.Run(base, func(t *testing.T) {
			// arrange
			dir := t.TempDir()
			write(t, dir, "one.md", "---\ndate: 2026-01-01\n---\n\n# One\n\n# Sentence\n\n"+
				`<a href="https://example.com/x">out</a> <a href="//cdn.example.com/y">cdn</a> <a href="rel/z">rel</a>`+"\n")
			root := os.DirFS("../..")
			site, err := New(Config{Content: content.NewDir(dir), Templates: root, Static: root, Base: base})
			if err != nil {
				t.Fatal(err)
			}
			out := t.TempDir()

			// act
			if _, err := site.Export(out); err != nil {
				t.Fatal(err)
			}
			index := readFile(t, filepath.Join(out, "index.html"))
			post := readFile(t, filepath.Join(out, "post", "one", "index.html"))

			// assert
			for _, want := range []string{
				`href="` + base + `/static/style.css?v=`, // stylesheet
				`href="` + base + `/post/one"`,           // post link
			} {
				if !strings.Contains(index, want) {
					t.Errorf("the index is missing %s in\n%s", want, index)
				}
			}
			if !strings.Contains(post, `href="`+base+`/"`) { // root link
				t.Errorf("the post is missing the root link %s/ in\n%s", base, post)
			}
			for _, want := range []string{`href="https://example.com/x"`, `href="//cdn.example.com/y"`, `href="rel/z"`} {
				if !strings.Contains(post, want) {
					t.Errorf("the post changed %s in\n%s", want, post)
				}
			}
		})
	}
}

// A dangling picture below the images folder is an error that names it, and
// the build does not report success after stopping at it.
func TestExportFailsOnAMissingPictureEntry(t *testing.T) {
	// arrange
	dir := t.TempDir()
	postFile(t, dir, "one.md", "---\ndate: 2026-01-01\n---\n", "One")
	images := filepath.Join(dir, "images")
	if err := os.MkdirAll(images, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(dir, "nowhere.jpg"), filepath.Join(images, "a-broken.jpg")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	write(t, images, "z-good.svg", "<svg xmlns=\"http://www.w3.org/2000/svg\"/>")
	site := testSite(t, dir)

	// act
	_, err := site.Export(t.TempDir())

	// assert
	if err == nil {
		t.Fatal("a picture that cannot be read must fail the build")
	}
	if !strings.Contains(err.Error(), "a-broken.jpg") {
		t.Errorf("the error must name the entry, got: %v", err)
	}
}

func TestExportPictureWithLongName(t *testing.T) {
	posts := t.TempDir()
	name := strings.Repeat("あ", 80) + ".png" // 244 bytes
	images := filepath.Join(posts, "images")
	if err := os.Mkdir(images, 0o755); err != nil {
		t.Fatal(err)
	}
	src := pngFile(t, images, name, 8, 8)
	media := "media/" + name
	write(t, posts, "one.md", "---\ndate: 2026-01-01\n---\n\n# One\n\n# Sentence\n\n![Picture](/"+media+")\n")
	out := t.TempDir()
	if _, err := testSite(t, posts).ExportWith(out, false); err != nil {
		t.Fatal(err)
	}
	if readFile(t, filepath.Join(out, media)) != readFile(t, src) {
		t.Error("the exported picture differs from the original")
	}
	files, err := readManifest(out)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(files, media) {
		t.Errorf("manifest is missing %s", media)
	}
}

func TestReplaceBuildFileLeavesNoTemporaryFile(t *testing.T) {
	dir := t.TempDir()
	name := strings.Repeat("a", 255)
	dest := filepath.Join(dir, name)
	if err := replaceBuildFile(dest, []byte("page")); err != nil {
		t.Fatal(err)
	}
	// Renaming a file over a folder must fail.
	if err := os.Remove(dest); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(dest, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := replaceBuildFile(dest, nil); err == nil {
		t.Fatal("replaced a folder with a file")
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != name {
		t.Errorf("unexpected files after replacement: %v", entries)
	}
}

// Several ordinary pictures are all copied.
func TestExportCopiesSeveralPictures(t *testing.T) {
	// arrange
	dir := t.TempDir()
	postFile(t, dir, "one.md", "---\ndate: 2026-01-01\n---\n", "One")
	images := filepath.Join(dir, "images")
	if err := os.MkdirAll(images, 0o755); err != nil {
		t.Fatal(err)
	}
	write(t, images, "a.jpg", "not really a picture")
	write(t, images, "b.svg", "<svg xmlns=\"http://www.w3.org/2000/svg\"/>")
	write(t, images, "c.png", "not really a picture either")
	site := testSite(t, dir)
	out := t.TempDir()

	// act
	_, err := site.Export(out)

	// assert
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"a.jpg", "b.svg", "c.png"} {
		if _, err := os.Stat(filepath.Join(out, "media", name)); err != nil {
			t.Errorf("%s was not copied: %v", name, err)
		}
	}
}

func TestWithLinks_Slash(t *testing.T) {
	cases := map[string]string{
		`<a href="/post/a">x</a>`:         `<a href="/post/a/">x</a>`,
		`<a href="/post/a#x">x</a>`:       `<a href="/post/a/#x">x</a>`,
		`<a href="/tag/meta?x=1">x</a>`:   `<a href="/tag/meta/?x=1">x</a>`,
		`<a href="/post/a/">x</a>`:        `<a href="/post/a/">x</a>`,
		`<a href="/post/a/b">x</a>`:       `<a href="/post/a/b">x</a>`,
		`<a href="/static/a.css">x</a>`:   `<a href="/static/a.css">x</a>`,
		`<a href="/media/p.png">x</a>`:    `<a href="/media/p.png">x</a>`,
		`<a href="https://e.com/post/a">`: `<a href="https://e.com/post/a">`,
		`<a href="//h/post/a">x</a>`:      `<a href="//h/post/a">x</a>`,
		`<a href="post/a">x</a>`:          `<a href="post/a">x</a>`,
		`<img src="/post/a">`:             `<img src="/post/a">`,
		`<p>see /post/a here</p>`:         `<p>see /post/a here</p>`,
		`<a href="/post/v1.2">x</a>`:      `<a href="/post/v1.2/">x</a>`,
	}
	for in, want := range cases {
		if got := string(withLinks([]byte(in), "", true)); got != want {
			t.Errorf("%s: got %s, want %s", in, got, want)
		}
	}
	got := string(withLinks([]byte(`<a href="/post/a#x">x</a>`), "/b", true))
	if got != `<a href="/b/post/a/#x">x</a>` {
		t.Errorf("with base: %s", got)
	}
	in := `<a href="/post/a">x</a>`
	if string(withLinks([]byte(in), "", false)) != in {
		t.Error("bare changed the page")
	}
}

func linksExport(t *testing.T, links string) string {
	t.Helper()
	dir := t.TempDir()
	postFile(t, dir, "open.md", "---\ndate: 2026-01-02\ntag: earth\n---\n", "Open")
	write(t, dir, "other.md", "---\ndate: 2026-01-03\ntag: sky\n---\n\n# Other\n\n# Sentence\n\nSee [open](/post/open) and [t](/tag/earth#x).\n")
	postFile(t, dir, "about.md", "---\ndate: 2025-01-01\npinned: true\n---\n", "About")
	root := os.DirFS("../..")
	s, err := New(Config{Content: content.NewDir(dir), Templates: root, Static: root, Links: links, Base: "/b"})
	if err != nil {
		t.Fatal(err)
	}
	out := t.TempDir()
	if _, err := s.ExportWith(out, false); err != nil {
		t.Fatal(err)
	}
	return out
}

var hrefValue = regexp.MustCompile(`href="(/[^"]*)"`)

func TestExport_LinksSlash(t *testing.T) {
	out := linksExport(t, "slash")
	seen := 0
	filepath.WalkDir(out, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(p, ".html") {
			return err
		}
		b, _ := os.ReadFile(p)
		for _, m := range hrefValue.FindAllStringSubmatch(string(b), -1) {
			path := strings.SplitN(strings.SplitN(m[1], "#", 2)[0], "?", 2)[0]
			if strings.HasPrefix(path, "//") {
				continue
			}
			seen++
			if !strings.HasSuffix(path, "/") && filepath.Ext(path) == "" {
				t.Errorf("%s: href %q has no slash", p, m[1])
			}
		}
		return nil
	})
	if seen == 0 {
		t.Fatal("no links seen")
	}
	b, _ := os.ReadFile(filepath.Join(out, "post", "other", "index.html"))
	if !strings.Contains(string(b), `href="/b/post/open/"`) || !strings.Contains(string(b), `href="/b/tag/earth/#x"`) {
		t.Errorf("body links not slashed: %s", b)
	}
}

func TestExport_LinksBareUnchanged(t *testing.T) {
	a, b := linksExport(t, ""), linksExport(t, "bare")
	for _, f := range []string{"index.html", "post/other/index.html", "404.html"} {
		x, _ := os.ReadFile(filepath.Join(a, f))
		y, _ := os.ReadFile(filepath.Join(b, f))
		if string(x) != string(y) || !strings.Contains(string(x), `href="/b/post/open"`) && f != "404.html" {
			t.Errorf("%s differs or is slashed", f)
		}
	}
}

// The list of the files can be taken away after the build; the site stays.
func TestRemoveManifestLeavesTheSite(t *testing.T) {
	// arrange
	site, _ := siteWithPosts(t)
	out := t.TempDir()
	if _, err := site.Export(out); err != nil {
		t.Fatal(err)
	}

	// act
	err := RemoveManifest(out)
	again := RemoveManifest(out)

	// assert
	if err != nil || again != nil {
		t.Fatalf("remove: %v, %v", err, again)
	}
	if _, err := os.Stat(filepath.Join(out, ".baumkuchen-build")); !os.IsNotExist(err) {
		t.Errorf("the list is still there: %v", err)
	}
	if _, err := os.Stat(filepath.Join(out, "index.html")); err != nil {
		t.Errorf("index.html: %v", err)
	}
}

func TestExportRobots(t *testing.T) {
	site, _ := siteWithPosts(t)
	site.origin, site.base = "https://example.org", "/baumkuchen"
	for _, block := range []bool{false, true} {
		site.blockRobots = block
		out := t.TempDir()
		if _, err := site.ExportWith(out, true); err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(out, "robots.txt")
		rec := httptest.NewRecorder()
		site.routes().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/robots.txt", nil))
		const line = "Sitemap: https://example.org/baumkuchen/sitemap.xml\n"
		body := rec.Body.String()
		if block && strings.Contains(body, "Sitemap:") || !block && !strings.HasSuffix(body, line) {
			t.Errorf("wrong sitemap line with block=%t: %q", block, body)
		}
		if got := readFile(t, path); got != rec.Body.String() {
			t.Errorf("build wrote %q, server gave %q", got, rec.Body.String())
		}
		for _, name := range []string{"index.html", "404.html", "post/hidden/index.html"} {
			page := readFile(t, filepath.Join(out, name))
			if strings.Contains(page, `<meta name="robots" content="noindex, nofollow">`) != (block || name != "index.html") {
				t.Errorf("wrong robots tag in %s with block=%t", name, block)
			}
		}
		if err := CleanBuild(out); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Errorf("expected robots.txt to be gone after clean, got %v", err)
		}
	}
}

func TestExportCanonical(t *testing.T) {
	for links, suffix := range map[string]string{LinksBare: "", LinksSlash: "/"} {
		t.Run(links, func(t *testing.T) {
			site, _ := siteWithPosts(t)
			site.origin, site.base, site.links = "https://x.org", "/blog", links
			out := t.TempDir()
			if _, err := site.Export(out); err != nil {
				t.Fatal(err)
			}
			for file, want := range map[string]string{
				"index.html":           "https://x.org/blog/",
				"post/open/index.html": "https://x.org/blog/post/open" + suffix,
				"tag/earth/index.html": "https://x.org/blog/tag/earth" + suffix,
				"404.html":             "",
			} {
				checkCanonical(t, readFile(t, filepath.Join(out, file)), want)
			}
		})
	}
}

func TestExportAITraining(t *testing.T) {
	site, _ := siteWithPosts(t)
	const allow = "User-agent: *\nAllow: /\n"
	for _, tc := range []struct {
		training string
		want     string
	}{
		{"", allow},
		{"block", allow + "Content-Usage: train-ai=n\n"},
		{"allow", allow + "Content-Usage: train-ai=y\n"},
	} {
		site.aiTraining = tc.training
		out := t.TempDir()
		if _, err := site.ExportWith(out, true); err != nil {
			t.Fatal(err)
		}
		if got := readFile(t, filepath.Join(out, "robots.txt")); got != tc.want {
			t.Errorf("ai_training %q wrote %q, want %q", tc.training, got, tc.want)
		}
	}
}

func TestExportLLMS(t *testing.T) {
	site, _ := siteWithPosts(t)
	site.origin = "https://example.org"
	out := t.TempDir()
	path := filepath.Join(out, "llms.txt")
	if _, err := site.Export(out); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("expected no llms.txt by default, got %v", err)
	}
	site.llmsEnabled = true
	if _, err := site.ExportWith(out, true); err != nil {
		t.Fatal(err)
	}
	body := readFile(t, path)
	if !strings.Contains(body, "[Open](https://example.org/post/open)") || strings.Contains(body, "Hidden") {
		t.Errorf("unexpected llms.txt with drafts enabled:\n%s", body)
	}
}

func TestExportReplacesOutputLinks(t *testing.T) {
	posts := t.TempDir()
	postFile(t, posts, "open.md", "---\ndate: 2026-01-02\n---\n", "Open")
	pngFile(t, posts, "apple-touch-icon.png", 180, 180)
	root := os.DirFS("../..")
	site, err := New(Config{
		Content: content.NewDir(posts), Templates: root, Static: root,
		URL: "https://example.org", LLMS: true, Title: "Test",
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"robots.txt", "sitemap.xml", "feed.xml", "llms.txt", "site.webmanifest", "apple-touch-icon.png"} {
		t.Run(name, func(t *testing.T) {
			out := t.TempDir()
			path := filepath.Join(out, name)
			target := write(t, t.TempDir(), name, "original")
			export := func() {
				t.Helper()
				if _, err := site.ExportWith(out, false); err != nil {
					t.Fatal(err)
				}
				if readFile(t, target) != "original" {
					t.Fatal("export changed the file outside the build")
				}
			}
			exportThroughLink := func() {
				t.Helper()
				if err := os.Symlink(target, path); err != nil {
					t.Fatal(err)
				}
				export()
				info, err := os.Lstat(path)
				if err != nil || !info.Mode().IsRegular() {
					t.Fatalf("expected a regular file in place of the link: %v", err)
				}
			}
			exportThroughLink()
			if err := os.Remove(path); err != nil {
				t.Fatal(err)
			}
			exportThroughLink()

			want := readFile(t, path)
			write(t, out, name, "stale")
			export()
			if readFile(t, path) != want {
				t.Error("export did not restore the generated file")
			}
			if err := CleanBuild(out); err != nil {
				t.Fatal(err)
			}
			if _, err := os.Lstat(path); !os.IsNotExist(err) {
				t.Errorf("file after clean: %v", err)
			}
		})
	}
}

func TestExportInterruptedBeforePostPages(t *testing.T) {
	names := []string{"sitemap.xml", "feed.xml", "llms.txt"}
	for _, retry := range []string{"disabled", "enabled", "writer files"} {
		t.Run(retry, func(t *testing.T) {
			posts, out := t.TempDir(), t.TempDir()
			postFile(t, posts, "current.md", "---\ndate: 2026-01-01\n---\n", "Current")
			site := draftSite(t, posts, "---\ndate: 2026-01-02\n---\n")
			if _, err := site.Export(out); err != nil {
				t.Fatal(err)
			}
			if err := CleanBuild(out); err != nil {
				t.Fatal(err)
			}
			if retry == "writer files" {
				for _, name := range names {
					write(t, out, name, "mine")
				}
			}
			block := write(t, out, "post", "in the way")
			site.origin, site.llmsEnabled = "https://example.org", true
			if _, err := site.Export(out); err == nil || !strings.Contains(err.Error(), "post") {
				t.Fatalf("expected failure writing a post page, got %v", err)
			}
			if err := os.Remove(block); err != nil {
				t.Fatal(err)
			}
			if err := CleanBuild(out); err != nil {
				t.Fatal(err)
			}
			site = draftSite(t, posts, "---\ndate: 2026-01-02\ndraft: true\n---\n")
			if retry == "enabled" {
				site.origin, site.llmsEnabled = "https://example.org", true
			}
			for range 2 {
				if _, err := site.Export(out); err != nil {
					t.Fatal(err)
				}
				for _, name := range names {
					path := filepath.Join(out, name)
					switch retry {
					case "disabled":
						if _, err := os.Lstat(path); !os.IsNotExist(err) {
							t.Errorf("%s should be absent, got %v", name, err)
						}
					case "enabled":
						body := readFile(t, path)
						if strings.Contains(body, "/post/hello") || !strings.Contains(body, "/post/current") {
							t.Errorf("%s does not list only the current post", name)
						}
					case "writer files":
						if readFile(t, path) != "mine" {
							t.Errorf("the writer's %s was changed", name)
						}
					}
				}
			}
		})
	}
}

// A folder with a space, a letter outside ASCII or a bare percent sign is
// escaped once, so the export works and every consumer reads the same address.
func TestExportEscapesBaseOnce(t *testing.T) {
	cases := map[string]string{
		"/my notes": "/my%20notes", "/café": "/caf%C3%A9",
		"/100%": "/100%25", "/my%20notes": "/my%20notes",
	}
	for base, folder := range cases {
		for _, links := range []string{LinksBare, LinksSlash} {
			dir := t.TempDir()
			write(t, dir, "one.md", "---\ndate: 2026-01-01\n---\n\n# One\n\n# Sentence\n\nHi.\n")
			root := os.DirFS("../..")
			site, err := New(Config{Content: content.NewDir(dir), Templates: root, Static: root,
				Base: base, URL: "https://site.test", Links: links, LLMS: true})
			if err != nil {
				t.Fatal(err)
			}
			out := t.TempDir()
			if _, err := site.Export(out); err != nil {
				t.Fatalf("base %q: %v", base, err)
			}
			tail := "/post/one"
			if links == LinksSlash {
				tail += "/"
			}
			want := "https://site.test" + folder + tail
			for _, f := range []string{"llms.txt", "sitemap.xml", "feed.xml", "post/one/index.html"} {
				got := readFile(t, filepath.Join(out, f))
				if !strings.Contains(got, want) {
					t.Errorf("base %q: %s lacks %s", base, f, want)
				}
				if strings.Contains(got, "%2520") || strings.Contains(got, "%25C3") {
					t.Errorf("base %q: %s is escaped twice", base, f)
				}
			}
		}
	}
}

func TestSlashLink_CharacterReferences(t *testing.T) {
	if c, width := attributeByte([]byte("&amp#x")); c != '&' || width != 4 {
		t.Errorf("attributeByte(&amp#x) = %q, %d, want '&', 4", c, width)
	}
	for in, want := range map[string]string{
		"/post/a&copy=2#x":            "/post/a&copy=2/#x",
		"/post/a&copy2#x":             "/post/a&copy2/#x",
		"/post/a&notit;#x":            "/post/a&notit;/#x",
		"/post/a&amp#x":               "/post/a&amp/#x",
		"/post/a&#35part":             "/post/a/&#35part",
		"/post/a&#x2F;b":              "/post/a&#x2F;b",
		"/post/a&eacute;#x":           "/post/a&eacute;/#x",
		"/post/other#here":            "/post/other/#here",
		"/post/other&#35;here":        "/post/other/&#35;here",
		"/post/other&#x23;here":       "/post/other/&#x23;here",
		"/post/other&#63;a=1":         "/post/other/&#63;a=1",
		"/post/other&num;here":        "/post/other/&num;here",
		"&#47;post/other#here":        "&#47;post/other/#here",
		"&#x2F;tag/go&#35;here":       "&#x2F;tag/go/&#35;here",
		"/tag/go?x=1":                 "/tag/go/?x=1",
		"/tag/go&#63;x=1":             "/tag/go/&#63;x=1",
		"/post/other&#47;more":        "/post/other&#47;more",
		"/post/other":                 "/post/other/",
		"//post/other#here":           "//post/other#here",
		"&#47;/post/other":            "&#47;/post/other",
		"https://x.test/post/other#a": "https://x.test/post/other#a",
		"/post/&#35;x":                "/post/&#35;x",
		"/post/a&amp;b#x":             "/post/a&amp;b/#x",
	} {
		if got := string(slashLink([]byte(in))); got != want {
			t.Errorf("slashLink(%q) = %q, want %q", in, got, want)
		}
	}
}

// A link where the build writes a page, an asset or a picture is replaced, and
// what it points at is left as it was.
func TestExportReplacesPageAssetAndMediaLinks(t *testing.T) {
	site, _ := siteWithPosts(t)
	for _, name := range []string{
		"index.html",
		filepath.Join("post", "open", "index.html"),
		filepath.Join("static", "style.css"),
		filepath.Join("media", "pic.jpg"),
	} {
		t.Run(name, func(t *testing.T) {
			out := t.TempDir()
			if _, err := site.Export(out); err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(out, name)
			target := write(t, t.TempDir(), "target", "original")
			if err := os.Remove(path); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(target, path); err != nil {
				t.Fatal(err)
			}
			if _, err := site.Export(out); err != nil {
				t.Fatal(err)
			}
			if readFile(t, target) != "original" {
				t.Error("export wrote through the link")
			}
			info, err := os.Lstat(path)
			if err != nil || !info.Mode().IsRegular() {
				t.Fatalf("expected a regular file in place of the link: %v", err)
			}
			if err := CleanBuild(out); err != nil {
				t.Fatal(err)
			}
			if _, err := os.Lstat(path); !os.IsNotExist(err) {
				t.Errorf("file after clean: %v", err)
			}
		})
	}
}

// A folder of the build that is a link to somewhere else is never written
// through: the export is refused, names the link, and the files outside stay.
func TestExportDoesNotWriteThroughALinkedFolder(t *testing.T) {
	for _, folder := range []string{"static", "static/fonts", "media", "media/trip", "post/open", "tag/earth"} {
		t.Run(folder, func(t *testing.T) {
			// arrange
			site, posts := siteWithPosts(t)
			trip := filepath.Join(posts, "images", "trip")
			if err := os.Mkdir(trip, 0o755); err != nil {
				t.Fatal(err)
			}
			write(t, trip, "pic.jpg", "trip")
			out := t.TempDir()
			outside := t.TempDir()
			names := []string{"style.css", "pic.jpg", "index.html"}
			for _, name := range names {
				write(t, outside, name, "outside "+name)
			}
			link := filepath.Join(out, filepath.FromSlash(folder))
			if err := os.MkdirAll(filepath.Dir(link), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(outside, link); err != nil {
				t.Skip("no links here:", err)
			}

			// act
			_, err1 := site.Export(out)
			_, err2 := site.Export(out)

			// assert
			for _, err := range []error{err1, err2} {
				if err == nil || !strings.Contains(err.Error(), link) {
					t.Errorf("the export must fail and name %s, got %v", link, err)
				} else if !strings.Contains(err.Error(), "Remove the link") || strings.Contains(err.Error(), "--clean") {
					t.Errorf("expected advice to remove the link only, got %v", err)
				}
			}
			for path := link; path != out; path = filepath.Dir(path) {
				entries, err := os.ReadDir(filepath.Dir(path))
				if err != nil || len(entries) != 1 || entries[0].Name() != filepath.Base(path) {
					t.Errorf("want only %s, got %v, %v", path, entries, err)
				}
			}
			entries, err := os.ReadDir(outside)
			if err != nil {
				t.Fatal(err)
			}
			if len(entries) != len(names) {
				t.Errorf("the outside folder holds %d files, want %d", len(entries), len(names))
			}
			for _, name := range names {
				b, err := os.ReadFile(filepath.Join(outside, name))
				if err != nil || string(b) != "outside "+name {
					t.Errorf("%s outside was changed: %q, %v", name, b, err)
				}
			}

			if err := os.Remove(link); err != nil {
				t.Fatal(err)
			}
			if _, err := site.Export(out); err != nil {
				t.Fatalf("export after removing the link: %v", err)
			}
		})
	}
}

func TestWithBaseLeavesMoreRawTextAlone(t *testing.T) {
	for _, name := range []string{"xmp", "iframe", "noembed", "noframes"} {
		in := `<` + name + `><a href="/in"></a></` + name + `><a href="/out">x</a>`
		want := `<` + name + `><a href="/in"></a></` + name + `><a href="/demo/out">x</a>`
		if got := string(withBase([]byte(in), "/demo")); got != want {
			t.Errorf("%s: got %s, want %s", name, got, want)
		}
	}
	in := `<a href="/a">x</a><plaintext><a href="/in"></plaintext><a href="/b">`
	want := `<a href="/demo/a">x</a><plaintext><a href="/in"></plaintext><a href="/b">`
	if got := string(withBase([]byte(in), "/demo")); got != want {
		t.Errorf("plaintext: got %s, want %s", got, want)
	}
}
