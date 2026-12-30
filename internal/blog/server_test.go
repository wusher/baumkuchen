package blog

import (
	"encoding/json"
	"encoding/xml"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/wusher/baumkuchen/internal/content"
)

// Every route the site answers on, and the ones it refuses.
func TestRoutesAnswer(t *testing.T) {
	// arrange
	site, _ := siteWithPosts(t)
	srv := httptest.NewServer(site.routes())
	defer srv.Close()

	cases := []struct {
		path  string
		want  int
		holds string
	}{
		{"/", http.StatusOK, "Open"},
		{"/post/open", http.StatusOK, "Open"},
		{"/post/hidden", http.StatusOK, "draft"}, // a draft still answers locally
		{"/post/about", http.StatusOK, "About"},
		{"/post/notes", http.StatusNotFound, ""}, // no depth, so no page
		{"/post/nothing-here", http.StatusNotFound, ""},
		{"/not-a-page", http.StatusNotFound, ""},
		{"/static/style.css", http.StatusOK, ".level"},
		{"/media/pic.jpg", http.StatusOK, ""},
	}

	for _, c := range cases {
		t.Run(c.path, func(t *testing.T) {
			// act
			res, err := http.Get(srv.URL + c.path)
			if err != nil {
				t.Fatal(err)
			}
			body, _ := io.ReadAll(res.Body)
			res.Body.Close()

			// assert
			if res.StatusCode != c.want {
				t.Errorf("%s gave %d, want %d", c.path, res.StatusCode, c.want)
			}
			if c.holds != "" && !strings.Contains(string(body), c.holds) {
				t.Errorf("%s does not hold %q", c.path, c.holds)
			}
		})
	}
}

// The index shows the drafts while the server runs, and never the files that
// carry no depth.
func TestIndexShowsDraftsWhileServing(t *testing.T) {
	// arrange
	site, _ := siteWithPosts(t)
	rec := httptest.NewRecorder()

	// act
	site.handleIndex(rec, httptest.NewRequest(http.MethodGet, "/", nil))

	// assert
	body := rec.Body.String()
	for _, want := range []string{"Open", "Hidden", "About", `<hr class="split">`, "draft"} {
		if !strings.Contains(body, want) {
			t.Errorf("the index does not hold %q", want)
		}
	}
	if strings.Contains(body, "No Depth Here") {
		t.Error("a file with no depth reached the index")
	}
}

// A post written after the site started shows up on the next request.
func TestReloadFindsANewPost(t *testing.T) {
	// arrange
	site, dir := siteWithPosts(t)
	postFile(t, dir, "later.md", "---\ndate: 2026-03-01\n---\n", "Later")
	rec := httptest.NewRecorder()

	// act
	site.handleIndex(rec, httptest.NewRequest(http.MethodGet, "/", nil))

	// assert
	if !strings.Contains(rec.Body.String(), "Later") {
		t.Error("a post written after the start did not appear")
	}
}

// A post that was already there is read again when it changes: the page shows
// the writing as it is now, not the writing from when the server started.
func TestReloadRereadsAChangedPost(t *testing.T) {
	// arrange
	site, dir := siteWithPosts(t)
	rec := httptest.NewRecorder()

	// act
	write(t, dir, "open.md",
		"---\ndate: 2026-01-02\ntag: earth\n---\n\n# Open\n\n# Sentence\n\n"+
			"A line written after the server started.\n")
	site.handlePost(rec, httptest.NewRequest(http.MethodGet, "/post/open", nil))

	// assert
	if !strings.Contains(rec.Body.String(), "written after the server started") {
		t.Errorf("the page does not hold the new writing: %s", rec.Body.String())
	}
}

// The development server reads templates from disk after it starts, injects
// the browser watcher, and changes the versions that watcher polls.
func TestLiveReloadsTemplatesAndCSS(t *testing.T) {
	// arrange
	root := templatesOnDisk(t)
	posts := t.TempDir()
	postFile(t, posts, "one.md", "---\ndate: 2026-01-01\n---\n", "One")
	files := os.DirFS(root)
	site, err := New(Config{
		Content: content.NewDir(posts), Templates: files, Static: files,
		LiveReload: true, DevFiles: true,
	})
	if err != nil {
		t.Fatal(err)
	}

	// act
	beforePage := servedIndex(site)
	beforeVersion := reloadVersions(t, site)
	indexPath := filepath.Join(root, "templates", "index.html")
	index, err := os.ReadFile(indexPath)
	if err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Dir(indexPath), filepath.Base(indexPath),
		strings.Replace(string(index), `<ol class="feed" role="list" aria-label="posts">`,
			`<ol class="feed fresh" role="list" aria-label="posts">`, 1))
	write(t, filepath.Join(root, "static"), "style.css", "body { color: blue; }")
	afterPage := servedIndex(site)
	afterVersion := reloadVersions(t, site)
	css := httptest.NewRecorder()
	site.routes().ServeHTTP(css,
		httptest.NewRequest(http.MethodGet, "/static/style.css?_reload=1", nil))
	var exported strings.Builder
	if err := site.renderTo(&exported, "index.html", pageData{}); err != nil {
		t.Fatal(err)
	}

	// assert
	if !strings.Contains(beforePage, "/__baumkuchen_reload") {
		t.Error("the served page does not carry the live reload watcher")
	}
	if !strings.Contains(afterPage, `class="feed fresh"`) {
		t.Error("a template edit did not reach the next request")
	}
	if strings.Contains(exported.String(), "/__baumkuchen_reload") {
		t.Error("the live reload watcher reached the shared export renderer")
	}
	if beforeVersion["templates"] == afterVersion["templates"] {
		t.Error("the template version did not change")
	}
	if beforeVersion["css"] == afterVersion["css"] {
		t.Error("the CSS version did not change")
	}
	if !strings.Contains(css.Body.String(), "color: blue") {
		t.Error("the changed stylesheet was not served from disk")
	}
}

// An edited post is reported through the reload protocol, so that a browser
// that is open refreshes itself: the writing has a version of its own, and it
// changes when a file changes.
func TestTheBrowserIsToldWhenAPostChanges(t *testing.T) {
	// arrange
	site, dir := siteWithPosts(t)
	before := reloadVersions(t, site)

	// act
	write(t, dir, "open.md",
		"---\ndate: 2026-01-02\ntag: earth\n---\n\n# Open\n\n# Sentence\n\n"+
			"A line written after the server started.\n")
	// the mark is held for a moment, so the store is given the time to look
	// at the writing again
	time.Sleep(VersionWindow + 20*time.Millisecond)
	after := reloadVersions(t, site)

	// assert
	if before["posts"] == "" || after["posts"] == "" {
		t.Fatalf("the reload endpoint does not say what the writing is: %v", after)
	}
	if before["posts"] == after["posts"] {
		t.Error("the writing did not change its version after an edit")
	}
	if !strings.Contains(liveReloadScript, "next.posts !== previous.posts") {
		t.Error("the watcher does not refresh the browser when the writing changes")
	}
}

// The files on disk belong to the development mode: without it, a change to a
// template on disk does not reach the page, and with it, it does.
func TestTheFilesOnDiskBelongToTheDevelopmentMode(t *testing.T) {
	// arrange
	root := templatesOnDisk(t)
	posts := t.TempDir()
	postFile(t, posts, "one.md", "---\ndate: 2026-01-01\n---\n", "One")
	files := os.DirFS(root)
	plain, err := New(Config{
		Content: content.NewDir(posts), Templates: files, Static: files, LiveReload: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	dev, err := New(Config{
		Content: content.NewDir(posts), Templates: files, Static: files,
		LiveReload: true, DevFiles: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	before := servedIndex(plain)

	// act
	changeTheTemplate(t, root)
	afterPlain := servedIndex(plain)
	afterDev := servedIndex(dev)

	// assert
	if !strings.Contains(before, `class="feed"`) {
		t.Fatal("the page does not carry the template it was made from")
	}
	if strings.Contains(afterPlain, `class="feed fresh"`) {
		t.Error("a template on disk reached the page without the development mode")
	}
	if !strings.Contains(afterDev, `class="feed fresh"`) {
		t.Error("the development mode did not read the template from disk")
	}
}

// The error in full is for the development mode: an ordinary server says that
// the page failed, and keeps the detail to itself.
func TestTheErrorInFullIsForTheDevelopmentMode(t *testing.T) {
	// arrange
	site, _ := siteWithPosts(t)
	site.liveReload = true // the server watches the writing

	// act
	plain := httptest.NewRecorder()
	site.render(plain, http.StatusInternalServerError, "nowhere.html", pageData{})
	full := httptest.NewRecorder()
	site.devErrors = true
	site.render(full, http.StatusInternalServerError, "nowhere.html", pageData{})

	// assert
	if strings.Contains(plain.Body.String(), "no page named") {
		t.Error("an ordinary server showed the error in full")
	}
	if !strings.Contains(full.Body.String(), "no page named") {
		t.Error("the development mode did not show the error in full")
	}
}

// templatesOnDisk makes a folder with the real templates and a stylesheet in
// it, and gives the folder back.
func templatesOnDisk(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	for _, dir := range []string{"templates", "static"} {
		if err := os.Mkdir(filepath.Join(root, dir), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"layout.html", "index.html", "post.html", "404.html"} {
		body, err := os.ReadFile(filepath.Join("..", "..", "templates", name))
		if err != nil {
			t.Fatal(err)
		}
		write(t, filepath.Join(root, "templates"), name, string(body))
	}
	write(t, filepath.Join(root, "static"), "style.css", "body { color: red; }")
	write(t, filepath.Join(root, "static"), "app.js", "//")
	if err := os.Mkdir(filepath.Join(root, "static", "fonts"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"literata.woff2", "jost.woff2"} {
		write(t, filepath.Join(root, "static", "fonts"), f, f)
	}
	return root
}

// changeTheTemplate marks the template on disk, so that a server watching it
// can see that it changed.
func changeTheTemplate(t *testing.T, root string) {
	t.Helper()
	path := filepath.Join(root, "templates", "index.html")
	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(root, "templates"), "index.html",
		strings.Replace(string(body),
			`<ol class="feed" role="list" aria-label="posts">`,
			`<ol class="feed fresh" role="list" aria-label="posts">`, 1))
}

func servedIndex(site *Site) string {
	rec := httptest.NewRecorder()
	site.handleIndex(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	return rec.Body.String()
}

func reloadVersions(t *testing.T, site *Site) map[string]string {
	t.Helper()
	rec := httptest.NewRecorder()
	site.handleLiveReload(rec, httptest.NewRequest(http.MethodGet, "/__baumkuchen_reload", nil))
	var versions map[string]string
	if err := json.NewDecoder(rec.Body).Decode(&versions); err != nil {
		t.Fatal(err)
	}
	return versions
}

// Ten requests for the reload mark inside a tenth of a second read the
// writing once, and not once for every request.
func TestTenReloadRequestsReadTheWritingOnce(t *testing.T) {
	// arrange
	dir := t.TempDir()
	postFile(t, dir, "one.md", "---\ndate: 2026-01-01\n---\n", "One")
	src := &countingSource{Source: content.NewDir(dir)}
	root := os.DirFS("../..")
	site, err := New(Config{
		Content: src, Templates: root, Static: root, LiveReload: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(site.routes())
	defer srv.Close()
	looks := src.looks
	// the window is let pass, so that the first request reads the writing
	time.Sleep(VersionWindow + 20*time.Millisecond)

	// act
	for i := 0; i < 10; i++ {
		res, err := http.Get(srv.URL + "/__baumkuchen_reload")
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
	}

	// assert
	if got := src.looks - looks; got != 1 {
		t.Errorf("the writing was read %d times for ten requests, want 1", got)
	}
}

// What the command prints when it starts.
func TestCountsAndIncomplete(t *testing.T) {
	// arrange
	site, _ := siteWithPosts(t)

	// act
	published, drafts, incomplete := site.Counts()
	inc := site.Incomplete()

	// assert
	if published != 2 || drafts != 1 || incomplete != 1 {
		t.Errorf("counts = %d published, %d drafts, %d incomplete; want 2, 1, 1",
			published, drafts, incomplete)
	}
	if len(inc) != 1 || inc[0].Slug != "notes" {
		t.Fatalf("incomplete = %v, want [notes]", slugs(inc))
	}
	if len(inc[0].Missing) != 5 {
		t.Errorf("missing lists %d depths, want 5", len(inc[0].Missing))
	}
}

// A page that is not there, and an address that cannot be listened on, are
// both reported rather than swallowed.
func TestTheSiteReportsWhatItCannotDo(t *testing.T) {
	// arrange
	site, _ := siteWithPosts(t)
	root := os.DirFS("../..")

	// act
	renderErr := site.renderTo(io.Discard, "nowhere.html", pageData{})
	serveErr := site.Serve("this is not an address")
	_, newErr := New(Config{Content: content.NewDir("no/such/folder"), Templates: root, Static: root})

	// assert
	if renderErr == nil {
		t.Error("an unknown page must give an error")
	}
	if serveErr == nil {
		t.Error("a bad address must give an error, not silence")
	}
	if newErr == nil {
		t.Error("a missing posts folder must give an error")
	}
}

// A post that names a colour carries it on the html element; one that does not
// leaves the attribute off, and the index never takes a post's colour.
func TestPageCarriesTheColour(t *testing.T) {
	// arrange
	dir := t.TempDir()
	write(t, dir, "teal.md", "---\ndate: 2026-01-02\ncolor: teal\n---\n\n# Teal\n\n# Sentence\n\nfine.\n")
	postFile(t, dir, "plain.md", "---\ndate: 2026-01-01\n---\n", "Plain")
	site := testSite(t, dir)
	srv := httptest.NewServer(site.routes())
	defer srv.Close()

	// act
	coloured := get(t, srv.URL+"/post/teal")
	plain := get(t, srv.URL+"/post/plain")
	index := get(t, srv.URL+"/")

	// assert
	if !strings.Contains(coloured, `data-color="teal"`) {
		t.Error("the page does not carry the colour it asked for")
	}
	if strings.Contains(plain, "data-color") {
		t.Error("a page that asked for nothing must carry no colour")
	}
	if strings.Contains(index, "data-color") {
		t.Error("the index must keep the site's own accent")
	}
}

// The pictures and the stylesheet are not a place to browse: a folder gives a
// 404, not a listing of what is in it.
func TestFoldersAreNotListed(t *testing.T) {
	// arrange
	site, _ := siteWithPosts(t)
	srv := httptest.NewServer(site.routes())
	defer srv.Close()

	// act
	cases := []string{"/media/", "/static/"}
	for _, path := range cases {
		t.Run(path, func(t *testing.T) {
			res, err := http.Get(srv.URL + path)
			if err != nil {
				t.Fatal(err)
			}
			body, _ := io.ReadAll(res.Body)
			res.Body.Close()

			// assert
			if res.StatusCode != http.StatusNotFound {
				t.Errorf("%s gave %d, want %d", path, res.StatusCode, http.StatusNotFound)
			}
			if strings.Contains(string(body), "pic.jpg") ||
				strings.Contains(string(body), "style.css") {
				t.Errorf("%s lists what it holds: %s", path, body)
			}
		})
	}
}

// A draft that is held back is not there, and says so.
func TestHeldBackDraftsAreNotThere(t *testing.T) {
	// arrange
	site, dir := siteWithPosts(t)
	site.hideDrafts = true
	srv := httptest.NewServer(site.routes())
	defer srv.Close()

	// act
	draft := get(t, srv.URL+"/post/hidden")
	index := get(t, srv.URL+"/")

	// assert
	if strings.Contains(index, "Hidden") {
		t.Error("a held back draft is on the index")
	}
	if strings.Contains(draft, "Hidden") {
		t.Error("a held back draft has a page of its own")
	}
	_ = dir
}

func get(t *testing.T, url string) string {
	t.Helper()
	res, err := http.Get(url)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	b, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// A post that names an opening depth carries it on the levels box, so the
// script can obey it. One that names nothing carries no attribute.
func TestPageCarriesTheOpeningDepth(t *testing.T) {
	// arrange
	dir := t.TempDir()
	write(t, dir, "opens.md",
		"---\ndate: 2026-01-02\ndepth: short\n---\n\n# Opens\n\n# Sentence\n\none.\n\n# Short\n\nthree.\n")
	postFile(t, dir, "plain.md", "---\ndate: 2026-01-01\n---\n", "Plain")
	site := testSite(t, dir)
	srv := httptest.NewServer(site.routes())
	defer srv.Close()

	// act
	named := get(t, srv.URL+"/post/opens")
	plain := get(t, srv.URL+"/post/plain")

	// assert
	if !strings.Contains(named, `data-depth="short"`) {
		t.Error("the page does not carry the depth it asked to open at")
	}
	if strings.Contains(plain, "data-depth") {
		t.Error("a page that asked for nothing must carry no depth")
	}
}

// A stylesheet inside the program cannot change, so a request for the reload
// mark does not read it again; the mark comes from the one reading at start.
func TestReloadRequestsDoNotReadTheStylesheetAgain(t *testing.T) {
	// arrange
	dir := t.TempDir()
	postFile(t, dir, "one.md", "---\ndate: 2026-01-01\n---\n", "One")
	root := &readCountFS{FS: os.DirFS("../..")}
	site, err := New(Config{
		Content: content.NewDir(dir), Templates: root, Static: root, LiveReload: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(site.routes())
	defer srv.Close()
	reads := root.css.Load()

	// act
	for i := 0; i < 10; i++ {
		res, err := http.Get(srv.URL + "/__baumkuchen_reload")
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
	}

	// assert
	if got := root.css.Load() - reads; got != 0 {
		t.Errorf("the stylesheet was read %d times for ten requests, want 0", got)
	}
}

type readCountFS struct {
	fs.FS
	css atomic.Int64
}

func (r *readCountFS) Open(name string) (fs.File, error) {
	if strings.HasSuffix(name, ".css") {
		r.css.Add(1)
	}
	return r.FS.Open(name)
}

func TestPost_TrailingSlashParity(t *testing.T) {
	site, _ := siteWithPosts(t)
	c1, b1 := tagGet(site, "/post/open")
	c2, b2 := tagGet(site, "/post/open/")
	if c1 != 200 || c2 != 200 || b1 != b2 {
		t.Errorf("status %d/%d, same = %v", c1, c2, b1 == b2)
	}
}

// The server hides every depth but the first, so the first paint shows one.
func TestPageHidesAllDepthsButTheFirst(t *testing.T) {
	// arrange
	dir := t.TempDir()
	write(t, dir, "deep.md",
		"---\ndate: 2026-01-02\n---\n\n# Deep\n\n# Sentence\n\none.\n\n# Short\n\nthree.\n")
	site := testSite(t, dir)
	srv := httptest.NewServer(site.routes())
	defer srv.Close()

	// act
	page := get(t, srv.URL+"/post/deep")

	// assert
	re := regexp.MustCompile(`<section class="level[^>]*>`)
	tags := re.FindAllString(page, -1)
	if len(tags) < 2 {
		t.Fatalf("want two or more depths, got %d", len(tags))
	}
	for _, tag := range tags {
		first := strings.Contains(tag, `data-i="0"`)
		if first && regexp.MustCompile(`\shidden[\s>=]`).MatchString(tag) {
			t.Errorf("the first depth is hidden: %s", tag)
		}
		if !first && !regexp.MustCompile(`\shidden[\s>=]`).MatchString(tag) {
			t.Errorf("a later depth is not hidden: %s", tag)
		}
	}
}

func TestRobots(t *testing.T) {
	_, dir := siteWithPosts(t)
	root := os.DirFS("../..")
	const allow = "User-agent: *\nAllow: /\n"
	const block = "User-agent: *\nDisallow: /\n"
	for _, tc := range []struct {
		rule     string
		training string
		body     string
	}{
		{"", "", allow},
		{"allow", "", allow},
		{"block", "", block},
		{"allow", "block", allow + "Content-Usage: train-ai=n\n"},
		{"allow", "allow", allow + "Content-Usage: train-ai=y\n"},
		{"block", "block", block},
		{"block", "allow", block},
	} {
		t.Run(tc.rule+"/"+tc.training, func(t *testing.T) {
			site, err := New(Config{
				Content: content.NewDir(dir), Templates: root, Static: root,
				Robots: tc.rule, AITraining: tc.training,
			})
			if err != nil {
				t.Fatal(err)
			}
			handler := site.routes()
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/robots.txt", nil))
			if rec.Code != http.StatusOK || rec.Body.String() != tc.body {
				t.Errorf("/robots.txt gave %d %q, want 200 %q", rec.Code, rec.Body.String(), tc.body)
			}
			if got := rec.Header().Get("Content-Type"); got != "text/plain; charset=utf-8" {
				t.Errorf("/robots.txt content type is %q", got)
			}

			const meta = `<meta name="robots" content="noindex, nofollow">`
			for _, path := range []string{"/", "/post/open", "/tag/earth", "/post/hidden", "/missing"} {
				rec := httptest.NewRecorder()
				handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
				status := http.StatusOK
				if path == "/missing" {
					status = http.StatusNotFound
				}
				if rec.Code != status {
					t.Errorf("%s gave %d, want %d", path, rec.Code, status)
				}
				want := tc.rule == "block" || path == "/post/hidden" || path == "/missing"
				if want && !strings.Contains(rec.Body.String(), meta) {
					t.Errorf("%s is missing %s", path, meta)
				}
				if !want && strings.Contains(rec.Body.String(), `name="robots"`) {
					t.Errorf("%s has an unexpected robots tag", path)
				}
			}
		})
	}
}

func checkCanonical(t *testing.T, page, want string) {
	t.Helper()
	head, _, _ := strings.Cut(page, "</head>")
	if want == "" {
		if strings.Contains(head, `rel="canonical"`) || strings.Contains(head, `property="og:url"`) {
			t.Errorf("unexpected address in %s", head)
		}
		return
	}
	for _, tag := range []string{
		`<link rel="canonical" href="` + want + `">`,
		`<meta property="og:url" content="` + want + `">`,
	} {
		if strings.Count(head, tag) != 1 {
			t.Errorf("want one %s in %s", tag, head)
		}
	}
}

func TestServerCanonical(t *testing.T) {
	dir := t.TempDir()
	postFile(t, dir, "x.md", "---\ntag: t\n---\n", "X")
	root := os.DirFS("../..")
	site, err := New(Config{
		Content: content.NewDir(dir), Templates: root, Static: root,
		URL: "https://x.org/", Base: "blog/", Links: LinksSlash,
	})
	if err != nil {
		t.Fatal(err)
	}
	handler := site.routes()
	for path, want := range map[string]string{
		"/":        "https://x.org/blog/",
		"/post/x":  "https://x.org/blog/post/x/",
		"/post/x/": "https://x.org/blog/post/x/",
		"/tag/t":   "https://x.org/blog/tag/t/",
		"/tag/t/":  "https://x.org/blog/tag/t/",
		"/missing": "",
	} {
		t.Run(path, func(t *testing.T) {
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
			checkCanonical(t, rec.Body.String(), want)
		})
	}
}

func TestSharingTagsWithoutURL(t *testing.T) {
	dir := t.TempDir()
	// The XML decoder cannot read the inline SVG in the default icon URL.
	write(t, dir, "favicon.svg", "<svg/>")
	postFile(t, dir, "x.md", "---\ndate: 2026-01-02\ntag: t\n---\n", `Tom & "Jerry"`)
	postFile(t, dir, "page.md", "---\npinned: true\ndate: 2026-01-02\ntag: t\n---\n", "Page")
	postFile(t, dir, "missing.md", "", "Missing")
	postFile(t, dir, "bad.md", "---\ndate: yesterday\n---\n", "Bad")
	site := testSite(t, dir)
	site.title = "Journal"
	handler := site.routes()
	for _, c := range []struct {
		path, title, kind string
	}{
		{"/", "Journal", "website"},
		{"/tag/t", "t", "website"},
		{"/post/page", "Page", "website"},
		{"/post/x", "Tom &amp; &#34;Jerry&#34;", "article"},
		{"/post/missing", "Missing", "article"},
		{"/post/bad", "Bad", "article"},
		{"/404", "Not here", "website"},
	} {
		t.Run(c.path, func(t *testing.T) {
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, c.path, nil))
			head, _, _ := strings.Cut(rec.Body.String(), "</head>")
			checkCanonical(t, head, "")
			description := DefaultDescription
			if strings.HasPrefix(c.path, "/post/") {
				description = "A short line about it."
			}
			tags := []string{
				`<meta property="og:title" content="` + c.title + `">`,
				`<meta property="og:description" content="` + description + `">`,
				`<meta property="og:site_name" content="Journal">`,
				`<meta property="og:type" content="` + c.kind + `">`,
				`<meta name="twitter:card" content="summary">`,
			}
			if c.path == "/post/x" {
				tags = append(tags,
					`<meta property="article:published_time" content="2026-01-02">`,
					`<meta property="article:tag" content="t">`,
				)
				decoder := xml.NewDecoder(strings.NewReader(rec.Body.String()))
				decoder.Strict = false
				decoder.AutoClose = xml.HTMLAutoClose
				decoder.Entity = xml.HTMLEntity
				var page struct {
					Title string `xml:"head>title"`
				}
				if err := decoder.Decode(&page); err != nil || page.Title != `Tom & "Jerry" · Journal` {
					t.Errorf("parsed title %q, error %v", page.Title, err)
				}
			} else if strings.Contains(head, `property="article:`) {
				t.Errorf("unexpected article details in %s", head)
			}
			for _, tag := range tags {
				if !strings.Contains(head, tag) {
					t.Errorf("missing %s in %s", tag, head)
				}
			}
		})
	}
}

func TestServerAndBuildLanguageAndAuthor(t *testing.T) {
	dir := t.TempDir()
	postFile(t, dir, "x.md", "", "X")
	root := os.DirFS("../..")
	for _, tc := range []struct {
		lang, author, wantLang, wantAuthor string
	}{
		{"", "", "en", ""},
		{"de", `A "B" C`, "de", `<meta name="author" content="A &#34;B&#34; C">`},
	} {
		t.Run(tc.wantLang, func(t *testing.T) {
			site, err := New(Config{
				Content: content.NewDir(dir), Templates: root, Static: root,
				Lang: tc.lang, Author: tc.author,
			})
			if err != nil {
				t.Fatal(err)
			}
			out := t.TempDir()
			if _, err := site.Export(out); err != nil {
				t.Fatal(err)
			}
			handler := site.routes()
			for path, file := range map[string]string{"/": "index.html", "/post/x": "post/x/index.html", "/missing": "404.html"} {
				rec := httptest.NewRecorder()
				handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
				for source, page := range map[string]string{"server": rec.Body.String(), "build": readFile(t, filepath.Join(out, file))} {
					head, _, _ := strings.Cut(page, "</head>")
					if !strings.Contains(head, `<html lang="`+tc.wantLang+`" data-theme="auto"`) {
						t.Errorf("%s %s lacks language %q", source, path, tc.wantLang)
					}
					if tc.wantAuthor == "" {
						if strings.Contains(head, `name="author"`) {
							t.Errorf("%s %s has an unexpected author", source, path)
						}
					} else if strings.Count(head, tc.wantAuthor) != 1 {
						t.Errorf("%s %s should have one %s", source, path, tc.wantAuthor)
					}
				}
			}
		})
	}
}

func TestServeSitemap(t *testing.T) {
	_, dir := siteWithPosts(t)
	postFile(t, dir, "hidden.md", "---\ndraft: true\ntag: secret\n---\n", "Hidden")
	site := testSite(t, dir)
	handler := site.routes()
	get := func(path string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		return rec
	}
	if get("/post/hidden").Code != http.StatusOK {
		t.Fatal("draft is hidden")
	}
	if got := get("/sitemap.xml").Code; got != http.StatusNotFound {
		t.Errorf("without url got %d", got)
	}
	site.origin, site.base = "https://example.org", "/baumkuchen"
	rec := get("/sitemap.xml")
	if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "application/xml; charset=utf-8" {
		t.Fatalf("unexpected response %d %v", rec.Code, rec.Header())
	}
	out := t.TempDir()
	if _, err := site.Export(out); err != nil {
		t.Fatal(err)
	}
	body := rec.Body.String()
	if body != readFile(t, filepath.Join(out, "sitemap.xml")) || !strings.Contains(body, "/post/open") || strings.Contains(body, "hidden") || strings.Contains(body, "secret") {
		t.Errorf("unexpected server sitemap %s", body)
	}
	site.blockRobots = true
	if got := get("/sitemap.xml").Code; got != http.StatusNotFound {
		t.Errorf("with block got %d", got)
	}
}

func TestSitemapSeesNewPostWithoutPageRequest(t *testing.T) {
	_, dir := siteWithPosts(t)
	site := testSite(t, dir)
	site.origin = "https://example.org"
	h := site.routes()
	get := func(p string) string {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, p, nil))
		return rec.Body.String()
	}
	_ = get("/sitemap.xml")
	postFile(t, dir, "fresh.md", "", "Fresh")
	if body := get("/sitemap.xml"); !strings.Contains(body, "/post/fresh") {
		t.Errorf("served sitemap misses a new post:\n%s", body)
	}
}

// The /robots.txt handler reloads the posts itself: its Sitemap: line depends
// on the posts (the 50000 limit), so a stale store would give a wrong answer.
func TestRobotsReloadsPostsWithoutPageRequest(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "posts"), 0o755); err != nil {
		t.Fatal(err)
	}
	site := testSite(t, dir)
	site.origin = "https://example.org"
	h := site.routes()
	get := func(p string) {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, p, nil))
	}
	get("/robots.txt")
	postFile(t, dir, "fresh.md", "", "Fresh")
	get("/robots.txt")
	for _, p := range site.store.Published() {
		if p.Slug == "fresh" {
			return
		}
	}
	t.Error("/robots.txt did not reload the posts")
}

func TestServeLLMS(t *testing.T) {
	site, _ := siteWithPosts(t)
	site.origin, site.base = "https://example.org", "/blog"
	handler := site.routes()
	get := func() *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/llms.txt", nil))
		return rec
	}
	if got := get().Code; got != http.StatusNotFound {
		t.Errorf("disabled llms.txt returned %d", got)
	}
	site.llmsEnabled = true
	out := t.TempDir()
	if _, err := site.Export(out); err != nil {
		t.Fatal(err)
	}
	rec := get()
	if rec.Code != http.StatusOK || rec.Body.String() != readFile(t, filepath.Join(out, "llms.txt")) {
		t.Errorf("llms.txt differs from build, got %d %s", rec.Code, rec.Body)
	}
	site.blockRobots = true
	if got := get().Code; got != http.StatusNotFound {
		t.Errorf("blocked llms.txt returned %d", got)
	}
}
