// The running server: the pages it builds, the routes it answers, and the one
// renderer that the build shares with it.
package blog

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"io"
	"io/fs"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"path"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/wusher/baumkuchen/internal/content"
)

// Config is what a site needs to run. The two file systems are handed in by
// the command, because //go:embed reads paths from the folder of the package
// that asks for them, and templates/ and static/ live at the top of the tree.
type Config struct {
	// Content is where the markdown and the pictures come from: a folder on
	// disk, or files carried inside the program.
	Content   content.Source
	Templates fs.FS // holds templates/*.html
	Static    fs.FS // holds static/*
	// URL is the public origin of the site.
	URL string
	// Base is the folder the built site is published in, if it is not the
	// root: "/baumkuchen" for a GitHub project page. The running server
	// always answers at the root and ignores this.
	Base string
	// Links is the form of the links in a build: bare or slash. Empty is bare.
	Links string
	// Robots is the rule for all crawlers. Empty means allow.
	Robots string
	// AITraining is the preference for AI training. Empty states none.
	AITraining string
	// LLMS publishes a Markdown index at /llms.txt.
	LLMS bool
	// Title is the name of the site.
	Title string
	// Heading is the homepage h1. Empty hides it.
	Heading string
	// Lang and Author apply to every page.
	Lang   string
	Author string
	// Description is the description meta tag of the index. Empty means
	// DefaultDescription.
	Description string
	// Image names the default picture in images/ for a shared link.
	Image string
	// Favicon is the picture on the tab, when the settings or a flag name
	// one. It is empty when the picture in the writing is used.
	Favicon string
	// FaviconSource says where the picture named by Favicon is read from: a
	// folder on the disk of the machine, or the files carried inside the
	// program. A bundle carries its picture with it, and the picture is
	// read from there and not from the disk of the machine it runs on.
	// When it is not given, the picture is read from the content.
	FaviconSource content.Source
	// LiveReload tells an open browser when the writing changes, so that an
	// edited post refreshes the page instead of waiting for the writer to
	// press the button. The running server always does this.
	LiveReload bool
	// DevFiles says the templates and the stylesheet come from disk, and are
	// read again when they change. Only the development mode asks for it.
	DevFiles bool
	// HideDrafts holds the drafts back. They are off the index and their
	// addresses give a 404, so a site on the network shows only what is
	// finished. By default they are shown, marked as drafts, because a
	// writer wants to read them as a reader would.
	HideDrafts bool
	// DevErrors shows a page that failed to render, with the error on it,
	// rather than a log line and an empty page.
	DevErrors bool
	// Info says what is happening, as the site goes along. It is thrown away
	// when the program is asked to be quiet.
	Info *log.Logger
	// Warn says what is wrong with the posts. It is never thrown away: a
	// warning is a thing the writer has to know.
	Warn *log.Logger
}

// Site is one blog: the posts it has read, and the pages it can write.
type Site struct {
	store       *Store
	pages       map[string]*template.Template
	src         content.Source
	media       fs.FS
	templates   fs.FS
	static      fs.FS
	origin      string
	base        string
	links       string
	blockRobots bool
	aiTraining  string
	llmsEnabled bool
	title       string
	heading     string
	lang        string
	author      string
	description string
	image       string
	favicon     favicon
	touchIcon   favicon
	webmanifest []byte
	liveReload  bool
	devFiles    bool
	hideDrafts  bool
	devErrors   bool
	info        *log.Logger
	warn        *log.Logger

	templatesMu     sync.RWMutex
	templateVersion string
	templateSeen    string
	// cssVersion is the mark of the stylesheet. It is read once, because the
	// stylesheet inside the program cannot change; the development mode
	// reads it again, because there it comes from disk.
	cssVersion string
	// assets holds the served stylesheet and the hash of each static file.
	// It is built again in the development mode, under templatesMu.
	assets *assetTable
}

// New reads the posts and builds the pages.
func New(cfg Config) (*Site, error) {
	// A site that was made without a logger says nothing: the log of the
	// program is the one that says what is happening, and the one that says
	// what is wrong.
	if cfg.Info == nil {
		cfg.Info = log.New(io.Discard, "", 0)
	}
	if err := ValidLinks(cfg.Links); err != nil {
		return nil, err
	}
	origin, err := cleanURL(cfg.URL)
	if err != nil {
		return nil, err
	}
	if err := ValidLLMS(origin, cfg.LLMS); err != nil {
		return nil, err
	}
	if cfg.Robots != "" {
		if err := ValidRobots(cfg.Robots); err != nil {
			return nil, err
		}
	}
	if err := ValidAITraining(cfg.AITraining); err != nil {
		return nil, err
	}
	if cfg.Lang == "" {
		cfg.Lang = Defaults().Lang
	}
	if err := ValidLang(cfg.Lang); err != nil {
		return nil, err
	}
	// The default is applied here, once, so every page reads one value.
	description := cfg.Description
	if description == "" {
		description = DefaultDescription
	}
	if cfg.Warn == nil {
		cfg.Warn = log.New(io.Discard, "", 0)
	}
	src := cfg.Content
	if src == nil {
		return nil, fmt.Errorf("no content to read")
	}
	media, err := src.Media()
	if err != nil {
		return nil, fmt.Errorf("read the pictures: %w", err)
	}
	icon, err := loadFavicon(src, cfg.FaviconSource, cfg.Favicon)
	if err != nil {
		return nil, err
	}
	touch, err := ReadTouchIcon(src)
	if err != nil {
		return nil, err
	}
	pages, err := buildPages(cfg.Templates)
	if err != nil {
		return nil, fmt.Errorf("read templates: %w", err)
	}
	templateVersion, err := filesVersion(cfg.Templates, "templates/*.html")
	if err != nil {
		return nil, fmt.Errorf("read templates: %w", err)
	}
	cssVersion, err := filesVersion(cfg.Static, "static/*.css")
	if err != nil {
		return nil, fmt.Errorf("read stylesheet: %w", err)
	}
	assets, err := newAssetTable(cfg.Static)
	if err != nil {
		return nil, err
	}
	s := &Site{
		assets:          assets,
		cssVersion:      cssVersion,
		store:           NewStoreFrom(src),
		pages:           pages,
		src:             src,
		media:           media,
		templates:       cfg.Templates,
		static:          cfg.Static,
		origin:          origin,
		base:            cleanBase(cfg.Base),
		links:           cfg.Links,
		blockRobots:     cfg.Robots == RobotsBlock,
		aiTraining:      cfg.AITraining,
		llmsEnabled:     cfg.LLMS,
		title:           cfg.Title,
		heading:         cfg.Heading,
		lang:            cfg.Lang,
		author:          cfg.Author,
		description:     description,
		image:           cfg.Image,
		favicon:         icon,
		liveReload:      cfg.LiveReload,
		devFiles:        cfg.DevFiles,
		hideDrafts:      cfg.HideDrafts,
		devErrors:       cfg.DevErrors,
		info:            cfg.Info,
		warn:            cfg.Warn,
		templateVersion: templateVersion,
		templateSeen:    templateVersion,
	}
	if touch != nil {
		s.touchIcon = favicon{name: touchIconName, mediaType: "image/png", data: touch}
	}
	s.webmanifest, err = s.makeWebmanifest("")
	if err != nil {
		return nil, err
	}
	s.store.warn = cfg.Warn
	if err = s.store.Refresh(); err != nil {
		return nil, fmt.Errorf("read posts: %w", err)
	}
	return s, nil
}

// say says what is happening, as the site goes along.
//
// The quiet flag of the program hides it.
func (s *Site) say(format string, args ...any) {
	s.info.Printf(format, args...)
}

// warn says what is wrong with the posts. It is never hidden.
func (s *Site) warnf(format string, args ...any) {
	s.warn.Printf(format, args...)
}

// Counts gives what the command prints when it starts.
func (s *Site) Counts() (published, drafts, incomplete int) {
	return len(s.store.Published()), len(s.store.Drafts()), len(s.store.Incomplete())
}

// Incomplete gives the files that carry no depth, so the command can name them.
func (s *Site) Incomplete() []*Post { return s.store.Incomplete() }

type pageData struct {
	Title string
	Post  *Post
	// Path is the escaped root path. A missing page has no address.
	Path       string
	Canonical  string
	ShareImage *shareImage
	builtMedia fs.FS
	Structured template.JS
	// Pinned holds the pages that sit above the posts; Posts holds the rest.
	// The index puts a line between the two.
	Pinned []*Post
	Posts  []*Post
	// Color is the accent of the page being shown, if it asked for one.
	Color string
	// Site is the name of the whole site, for the tab and the wordmark.
	Site    string
	Heading string
	// TagName is the tag a tag page lists. It stands in for Heading.
	TagName string
	Lang    string
	Author  string
	// Description is the text of the description meta tag.
	Description string
	NoIndex     bool
	HasFeed     bool
	Favicon     string
	TouchIcon   string
	Year        int
	// assets is set by renderTo; the Static method reads it.
	assets *assetTable
}

// PostPath gives the address of a post: /post/ and then the slug as ONE path
// segment. A slug is a file name, so it may hold a #, a ?, a %, a space or a
// letter outside ASCII; each is escaped so a browser reads the whole slug as
// the path and never as a fragment, a query or an escape. The slug itself is
// kept as it is for the lookup and for the folder an export writes.
func PostPath(slug string) string {
	return "/post/" + url.PathEscape(slug)
}

// TagPath gives the address of a tag page: /tag/ and then the tag as ONE path
// segment, escaped the way PostPath escapes a slug, so a tag with a space, a
// slash or a letter outside ASCII still reads as the whole tag.
func TagPath(tag string) string {
	return "/tag/" + url.PathEscape(tag)
}

// AbsoluteURL returns the published address of an escaped root path.
// Both the server and the build use the configured base and link style.
// Without a public address it returns an empty string.
func (s *Site) AbsoluteURL(rootPath string) string {
	return absoluteURL(s.origin, s.base, s.links, rootPath)
}

// PublicBase gives the escaped folder of a build, or an empty string at the root.
func (f File) PublicBase() string {
	return cleanBase(f.Base)
}

// IndexURL gives the public address of the index for the settings of a build.
func (f File) IndexURL() string {
	origin, _ := cleanURL(f.URL)
	return absoluteURL(origin, f.PublicBase(), f.Links, "/")
}

func absoluteURL(origin, base, links, rootPath string) string {
	if origin == "" {
		return ""
	}
	if links == LinksSlash {
		rootPath = string(slashLink([]byte(rootPath)))
	}
	return origin + base + rootPath
}

// withTag marks a page as the page of one tag. The server and the export
// both use it, so the heading and the title come out the same in both.
func (d pageData) withTag(tag string) pageData {
	d.Path = TagPath(tag)
	d.TagName = tag
	d.Title = tag
	return d
}

// buildPages joins each page to the layout in its own template set,
// because every page file gives its content the same name.
func buildPages(files fs.FS) (map[string]*template.Template, error) {
	funcs := template.FuncMap{
		"join":     strings.Join,
		"dec":      func(n int) int { return n - 1 },
		"postPath": PostPath,
		"tagPath":  TagPath,
	}
	pages := map[string]*template.Template{}
	for _, name := range []string{"index.html", "post.html", "404.html"} {
		t, err := template.New(name).Funcs(funcs).
			ParseFS(files, "templates/layout.html", "templates/"+name)
		if err != nil {
			return nil, err
		}
		pages[name] = t
	}
	return pages, nil
}

func (s *Site) robotsText(hasSitemap bool) []byte {
	if s.blockRobots {
		return []byte("User-agent: *\nDisallow: /\n")
	}
	body := "User-agent: *\nAllow: /\n"
	switch s.aiTraining {
	case AITrainingBlock:
		body += "Content-Usage: train-ai=n\n"
	case AITrainingAllow:
		body += "Content-Usage: train-ai=y\n"
	}
	if hasSitemap {
		body += "Sitemap: " + s.AbsoluteURL("/") + "sitemap.xml\n"
	}
	return []byte(body)
}

// routes gives the handler for the whole site. The pictures are served from
// the content, so a writer can add one without a build.
func (s *Site) routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/robots.txt", func(w http.ResponseWriter, _ *http.Request) {
		s.reload()
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		pages, err := s.sitemapPages()
		_, _ = w.Write(s.robotsText(err == nil && pages != nil))
	})
	serveGenerated := func(contentType string, generate func() ([]byte, error)) http.HandlerFunc {
		return func(w http.ResponseWriter, _ *http.Request) {
			s.reload()
			body, err := generate()
			if err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			if body == nil {
				s.notFound(w)
				return
			}
			w.Header().Set("Content-Type", contentType+"; charset=utf-8")
			_, _ = w.Write(body)
		}
	}
	mux.HandleFunc("/sitemap.xml", serveGenerated("application/xml", s.sitemap))
	mux.HandleFunc("/feed.xml", serveGenerated("application/atom+xml", s.feed))
	mux.HandleFunc("/llms.txt", serveGenerated("text/plain", s.llmsText))
	mux.HandleFunc("/static/style.css", s.serveStylesheet)
	mux.Handle("/static/", filesOnly(s.static))
	mux.Handle("/media/", http.StripPrefix("/media/",
		filesOnly(s.media)))
	for _, icon := range []favicon{s.favicon, s.touchIcon} {
		if icon.name != "" {
			mux.HandleFunc("/"+icon.name, icon.serve)
		}
	}
	mux.HandleFunc("/"+webmanifestName, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/manifest+json")
		_, _ = w.Write(s.webmanifest)
	})
	if s.liveReload {
		mux.HandleFunc("/__baumkuchen_reload", s.handleLiveReload)
	}
	mux.HandleFunc("/post/", s.handlePost)
	mux.HandleFunc("/tag/", s.handleTag)
	mux.HandleFunc("/", s.handleIndex)
	return s.rejectMalformedTag(mux)
}

// rejectMalformedTag answers a /tag/ path with an empty segment ("/tag//",
// "/tag/a//") with a 404 itself. The mux would otherwise clean the path
// and redirect first, so the reader would see a 307 before the 404.
// A /tag/ or /post/ path with a "." or ".." segment ("/tag/%2e%2e") gets the
// same 404: the mux would clean it to "/" and show the index under a
// address that is not the index.
func (s *Site) rejectMalformedTag(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := r.URL.Path
		if strings.HasPrefix(path, "/tag/") && strings.Contains(path, "//") {
			s.notFound(w)
			return
		}
		if (strings.HasPrefix(path, "/tag/") || strings.HasPrefix(path, "/post/")) && hasDotSegment(path) {
			s.notFound(w)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// hasDotSegment reports whether a path has a "." or ".." segment.
func hasDotSegment(path string) bool {
	for _, seg := range strings.Split(path, "/") {
		if seg == "." || seg == ".." {
			return true
		}
	}
	return false
}

// Listen opens the socket and gives the listener back.
//
// The socket is opened before anything is served, so the address is known
// before the site is announced: a port of 0 is a port the system picks, and
// the site has to say which one it got.
func (s *Site) Listen(addr string) (net.Listener, error) {
	return net.Listen("tcp", addr)
}

// ServeOn answers on the listener until it cannot, or until the program is
// told to stop. Ctrl+C lets the requests in flight finish before the server
// goes.
func (s *Site) ServeOn(ln net.Listener) error {
	srv := &http.Server{
		Handler:      s.routes(),
		ReadTimeout:  10 * time.Second,
		WriteTimeout: 30 * time.Second,
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	failed := make(chan error, 1)
	go func() { failed <- srv.Serve(ln) }()
	select {
	case err := <-failed:
		return err
	case <-ctx.Done():
		s.say("stopping")
		shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := srv.Shutdown(shutdown); err != nil && !errors.Is(err, http.ErrServerClosed) {
			return err
		}
		return nil
	}
}

// filesOnly serves the files, and never the folders.
//
// A file server will list a folder when it is asked for one. The pictures
// and the stylesheet are not a place to browse, so a folder is a 404.
func filesOnly(files fs.FS) http.Handler {
	server := http.FileServer(http.FS(files))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
		if info, err := fs.Stat(files, name); err == nil && info.IsDir() {
			http.NotFound(w, r)
			return
		}
		server.ServeHTTP(w, r)
	})
}

// serveStylesheet serves the stylesheet with the font hashes in it, the same
// bytes the build writes. The query string is ignored.
func (s *Site) serveStylesheet(w http.ResponseWriter, r *http.Request) {
	s.reloadStylesheet()
	s.templatesMu.RLock()
	css := s.assets.css
	s.templatesMu.RUnlock()
	w.Header().Set("Content-Type", "text/css; charset=utf-8")
	_, _ = w.Write(css)
}

func (s *Site) reload() {
	if err := s.store.Refresh(); err != nil {
		s.warnf("reload: %v", err)
	}
}

// reloadTemplates replaces the cached templates only after every page parses.
// A half-written template therefore leaves the last good page in place and is
// tried again after the file changes once more.
//
// The templates inside the program never change, so they are read again only
// when they come from disk: that is the development mode, and nothing else.
func (s *Site) reloadTemplates() {
	if !s.devFiles {
		return
	}
	version, err := filesVersion(s.templates, "templates/*.html")
	if err != nil {
		s.warnf("reload templates: %v", err)
		return
	}

	s.templatesMu.Lock()
	defer s.templatesMu.Unlock()
	if version == s.templateSeen {
		return
	}
	s.templateSeen = version
	pages, err := buildPages(s.templates)
	if err != nil {
		s.warnf("reload templates: %v", err)
		return
	}
	s.pages = pages
	s.templateVersion = version
}

// reloadStylesheet reads the mark of the stylesheet again, but only in the
// development mode: the stylesheet inside the program never changes.
func (s *Site) reloadStylesheet() {
	if !s.devFiles {
		return
	}
	version, err := filesVersion(s.static, "static/*.css")
	if err != nil {
		s.warnf("reload stylesheet: %v", err)
		return
	}
	assets, err := newAssetTable(s.static)
	if err != nil {
		s.warnf("reload stylesheet: %v", err)
		return
	}
	s.templatesMu.Lock()
	s.cssVersion = version
	s.assets = assets
	s.templatesMu.Unlock()
}

func filesVersion(files fs.FS, pattern string) (string, error) {
	names, err := fs.Glob(files, pattern)
	if err != nil {
		return "", err
	}
	h := sha256.New()
	for _, name := range names {
		body, err := fs.ReadFile(files, name)
		if err != nil {
			return "", err
		}
		_, _ = io.WriteString(h, name)
		_, _ = h.Write(body)
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// renderTo writes one page anywhere. The server and the build both use it, so
// a page cannot come out one way on screen and another way in the folder.
func (s *Site) renderTo(w io.Writer, name string, data pageData) error {
	data.Year = time.Now().Year()
	data.Site = s.title
	data.HasFeed = FeedOff(s.origin) == ""
	if data.Path != "" {
		// Even on the local server, name the page as it will be published.
		data.Canonical = s.AbsoluteURL(data.Path)
	}
	if s.origin != "" {
		data.ShareImage = s.shareImage(data.Post, data.builtMedia)
	}
	if s.touchIcon.name != "" {
		data.TouchIcon = "/" + s.touchIcon.name
	}
	data.Heading = s.heading
	data.Lang = s.lang
	data.Author = s.author
	data.Description = s.description
	data.NoIndex = s.blockRobots || name == "404.html" || (data.Post != nil && data.Post.Draft)
	if data.Post != nil {
		if d := data.Post.Description(); d != "" {
			data.Description = d
		}
	}
	var err error
	data.Structured, err = data.structuredData(name)
	if err != nil {
		return err
	}
	if s.favicon.name != "" {
		data.Favicon = "/" + s.favicon.name + "?v=" + assetHash(s.favicon.data)
	}
	s.reloadTemplates()
	s.reloadStylesheet()
	s.templatesMu.RLock()
	data.assets = s.assets
	t, ok := s.pages[name]
	s.templatesMu.RUnlock()
	if !ok {
		return fmt.Errorf("no page named %s", name)
	}
	return t.ExecuteTemplate(w, "layout", data)
}

// render writes one page, whole or not at all: the page is built first, so a
// template that fails gives a plain 500 with the error, never a half page or
// an empty 200.
func (s *Site) render(w http.ResponseWriter, status int, name string, data pageData) {
	var page bytes.Buffer
	if err := s.renderTo(&page, name, data); err != nil {
		s.warnf("render %s: %v", name, err)
		// the writer at the desk gets the error; anyone else gets no detail
		msg := "internal server error"
		if s.devErrors {
			msg = fmt.Sprintf("render %s: %v", name, err)
		}
		http.Error(w, msg, http.StatusInternalServerError)
		return
	}
	body := page.Bytes()
	if s.liveReload {
		body = bytes.Replace(body, []byte("</body>"), []byte(liveReloadScript+"</body>"), 1)
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_, _ = w.Write(body)
}

// handleLiveReload tells the browser what has changed, so that it can refresh
// itself.
//
// Three marks are given: the templates, the stylesheet and the writing. The
// first two are the files the pages are made from, and they move only in the
// development mode, where they come from disk; the third is the writing
// itself, so an edited post refreshes the browser and not only the page the
// writer happens to ask for.
func (s *Site) handleLiveReload(w http.ResponseWriter, _ *http.Request) {
	s.reloadTemplates()
	s.reloadStylesheet()
	s.templatesMu.RLock()
	cssVersion := s.cssVersion
	templateVersion := s.templateVersion
	s.templatesMu.RUnlock()
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]string{
		"css": cssVersion, "templates": templateVersion, "posts": s.store.Version(),
	})
}

const liveReloadScript = `<script>
(() => {
  let previous;
  async function check() {
    if (document.hidden) {
      setTimeout(check, 2000);
      return;
    }
    try {
      const response = await fetch('/__baumkuchen_reload', {cache: 'no-store'});
      const next = await response.json();
      if (previous && next.templates !== previous.templates) {
        location.reload();
        return;
      }
      if (previous && next.posts !== previous.posts) {
        location.reload();
        return;
      }
      if (previous && next.css !== previous.css) {
        document.querySelectorAll('link[rel="stylesheet"][href^="/static/"]').forEach(link => {
          const url = new URL(link.href);
          url.searchParams.set('_reload', Date.now());
          link.href = url;
        });
      }
      previous = next;
    } catch (_) {}
    setTimeout(check, 500);
  }
  check();
})();
</script>`

// visible gives the posts the index shows: all of them, drafts among them,
// unless the drafts are held back.
func (s *Site) visible() []*Post {
	all := s.store.Index()
	if !s.hideDrafts {
		return all
	}
	out := make([]*Post, 0, len(all))
	for _, p := range all {
		if !p.Draft {
			out = append(out, p)
		}
	}
	return out
}

func (s *Site) handleIndex(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		s.notFound(w)
		return
	}
	s.reload()
	pinned, rest := splitPinned(s.visible())
	s.render(w, http.StatusOK, "index.html", pageData{
		Path:   "/",
		Title:  s.title,
		Pinned: pinned,
		Posts:  rest,
	})
}

// taggedPosts gives the pages and the posts that carry exactly this tag. The
// match keeps case; drafts follow the same rule as the index.
func (s *Site) taggedPosts(tag string) (pinned, rest []*Post) {
	var match []*Post
	for _, p := range s.visible() {
		if p.Tag == tag {
			match = append(match, p)
		}
	}
	return splitPinned(match)
}

func (s *Site) handleTag(w http.ResponseWriter, r *http.Request) {
	// one trailing slash is the same page; any other slash stays unsafe
	tag := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/tag/"), "/")
	if !safeTag(tag) {
		s.notFound(w)
		return
	}
	s.reload()
	pinned, rest := s.taggedPosts(tag)
	if len(pinned)+len(rest) == 0 {
		s.notFound(w)
		return
	}
	s.render(w, http.StatusOK, "index.html", pageData{
		Pinned: pinned,
		Posts:  rest,
	}.withTag(tag))
}

func (s *Site) handlePost(w http.ResponseWriter, r *http.Request) {
	s.reload()
	slug := strings.Trim(strings.TrimPrefix(r.URL.Path, "/post/"), "/")
	p, ok := s.store.Get(slug)
	if !ok {
		s.notFound(w)
		return
	}
	if p.Draft && s.hideDrafts {
		// a draft that is held back is not there, and says so
		s.notFound(w)
		return
	}
	s.render(w, http.StatusOK, "post.html", pageData{Path: PostPath(p.Slug), Title: p.Title, Post: p, Color: p.Color})
}

func (s *Site) notFound(w http.ResponseWriter) {
	s.render(w, http.StatusNotFound, "404.html", pageData{Title: "Not here"})
}
