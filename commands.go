package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"

	"github.com/wusher/baumkuchen/internal/blog"
	"github.com/wusher/baumkuchen/internal/bundle"
	"github.com/wusher/baumkuchen/internal/content"
)

// errQuiet is an error the command has already said out loud. The run ends
// with the first code, and nothing more is printed.
var errQuiet = errors.New("quiet")

// work is one run of the program: what was asked for, and where to say it.
type work struct {
	in  io.Reader
	out io.Writer // where the result goes
	err io.Writer // where the log goes
	cmd *commandLine
	// set is the settings of the run, once they have been read.
	set *settings
	// bundled is the content carried inside the program, when it carries any.
	bundled fs.FS
	// info says what is happening, as the program goes along. The quiet flag
	// hides it.
	info *log.Logger
	// warning says what is wrong. It is never hidden: a warning is a thing
	// the writer has to know.
	warning *log.Logger
}

// dispatch reads the command line and does what it asks.
func dispatch(argv []string, stdin io.Reader, stdout, stderr io.Writer) error {
	cmd, err := readArgs(argv)
	if err != nil {
		return err
	}
	if stdin == nil {
		stdin = strings.NewReader("")
	}
	w := &work{in: stdin, out: stdout, err: stderr, cmd: cmd}
	w.setupLog()
	if cmd.name == "help" {
		return w.help()
	}
	if cmd.bool("help") {
		fmt.Fprint(stdout, usageText(cmd.name, cmd.named))
		return nil
	}
	// the version is asked for with a flag as well as with a command, so a
	// script can ask for it without knowing the commands
	if cmd.bool("version") {
		return w.version()
	}
	c, ok := commandByName(cmd.name)
	if !ok {
		return usagef("unknown command %s", cmd.name)
	}
	return c.run(w)
}

// help shows the help: the whole program, or the help of one command.
//
// The help is a command as well as a flag, so it can be asked for on its own:
// baumkuchen help, and baumkuchen help build.
func (w *work) help() error {
	if w.cmd.subject != "" {
		fmt.Fprint(w.out, commandUsage(w.cmd.subject))
		return nil
	}
	fmt.Fprint(w.out, programUsage())
	return nil
}

// setupLog sends the log to the error stream, where it belongs.
//
// The result of a command goes to the standard output, so a pipe gets the
// result and nothing else. The quiet flag hides the lines that say what is
// happening, and not the lines that say what is wrong: a warning is a thing
// the writer has to know.
func (w *work) setupLog() {
	err := w.err
	if err == nil {
		err = io.Discard
	}
	info := io.Writer(err)
	if w.cmd.bool("quiet") {
		info = io.Discard
	}
	w.info = log.New(info, "", 0)
	w.warning = log.New(err, "", 0)
}

// say says what is happening, as the program goes along.
//
// The quiet flag hides it, and a work that was made without a logger says
// nothing at all.
func (w *work) say(format string, args ...any) {
	if w.info == nil {
		return
	}
	w.info.Printf(format, args...)
}

// warn says what is wrong. It is never hidden.
func (w *work) warn(format string, args ...any) {
	if w.warning == nil {
		return
	}
	w.warning.Printf(format, args...)
}

// settings reads the settings for the run, with the flags on top of them.
func (w *work) settings() (*settings, error) {
	if w.set != nil {
		return w.set, nil
	}
	bundled, err := w.bundledContent()
	if err != nil {
		return nil, err
	}
	config, _ := w.cmd.text("config")
	set, err := findSettings(config, w.cmd.folder, bundled)
	if err != nil {
		return nil, err
	}
	for _, name := range []string{"title", "heading", "url", "base", "links", "robots"} {
		if v, ok := w.cmd.text(name); ok {
			set.file.Set(name, v)
		}
	}
	if err := blog.ValidRobots(set.file.Robots); err != nil {
		return nil, err
	}
	if err := blog.ValidAITraining(set.file.AITraining); err != nil {
		return nil, err
	}
	// the picture on the tab is told apart by where it was named: a path on
	// the command line starts in the working folder, and a path in the
	// settings file starts in the folder the settings file is in
	if v, ok := w.cmd.text("favicon"); ok {
		set.file.Set("favicon", v)
		set.faviconFlag = true
	}
	w.set = set
	return set, nil
}

// bundledContent gives the content carried inside this program, if it carries
// any. A program without them is not a fault.
func (w *work) bundledContent() (fs.FS, error) {
	if w.bundled != nil {
		return w.bundled, nil
	}
	exe, err := os.Executable()
	if err != nil {
		return nil, nil
	}
	files, ok, err := bundle.Open(exe)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, nil
	}
	w.bundled = files
	return files, nil
}

// postsFolder gives the folder the posts are read from.
//
// The folder named on the command line comes first, then the one in the
// environment, then the one in the settings. When none of them is there, the
// posts carried inside the program are used, if it carries any.
//
// A folder named on the command line that holds a settings file of its own
// is read through that file: the posts line in it says where the writing
// is, and that is where the writing is read from.
//
// The settings inside the program do not name a folder on the disk of the
// machine the program runs on: a path in them is a path inside the program.
// The posts are the ones it carries, and not the posts folder of the folder
// it happens to run in.
func (w *work) postsFolder(set *settings) (folder string, inside bool, err error) {
	folder, inside, _, err = w.postsWhere(set)
	return folder, inside, err
}

// postsWhere is postsFolder, and also says which source the folder came from:
// argument, BAUMKUCHEN_POSTS, settings or default. The posts inside the
// program are "default" here; the caller says "bundle" when it uses them.
func (w *work) postsWhere(set *settings) (folder string, inside bool, source string, err error) {
	if w.cmd.folder != "" {
		if !content.NewDir(w.cmd.folder).Exists() {
			return "", false, "argument", fmt.Errorf("no folder at %s", w.cmd.folder)
		}
		if set != nil && set.names("posts") && set.from != "" &&
			sameFolder(set.from, w.cmd.folder) {
			folder = set.resolve(set.file.Posts)
			if content.NewDir(folder).Exists() {
				return folder, false, "settings", nil
			}
			return "", false, "settings", namedPostsError(folder)
		}
		return w.cmd.folder, false, "argument", nil
	}
	if env := os.Getenv("BAUMKUCHEN_POSTS"); env != "" {
		if !content.NewDir(env).Exists() {
			return "", false, "BAUMKUCHEN_POSTS", fmt.Errorf("BAUMKUCHEN_POSTS: no folder at %s", env)
		}
		return env, false, "BAUMKUCHEN_POSTS", nil
	}
	if set.inside {
		return "", true, "default", nil
	}
	if set.file.Posts != "" {
		named := set.names("posts")
		source = "default"
		if named {
			source = "settings"
		}
		folder = set.resolve(set.file.Posts)
		if content.NewDir(folder).Exists() {
			return folder, false, source, nil
		}
		// a folder the settings name that is not there is a fault, and the
		// writing is not looked for anywhere else. The one way out is a
		// program that carries its own posts, when the name is only missing.
		if info, statErr := os.Stat(folder); statErr == nil && !info.IsDir() {
			return "", false, source, namedPostsError(folder)
		}
		if named {
			files, err := w.bundledContent()
			if err != nil {
				return "", false, source, err
			}
			if files == nil {
				return "", false, source, namedPostsError(folder)
			}
		}
	}
	return "", true, "default", nil
}

// namedPostsError says what is wrong with a posts folder the settings name:
// there is no folder at the path, or the path is a file.
func namedPostsError(folder string) error {
	if info, err := os.Stat(folder); err == nil && !info.IsDir() {
		return fmt.Errorf("the posts setting names %s, which is a file and not a folder", folder)
	}
	return fmt.Errorf("the posts setting names %s, and there is no folder there", folder)
}

// sameFolder says whether a path is in a folder: the settings file of the
// folder that was named is the one that speaks for it.
func sameFolder(path, folder string) bool {
	dir := filepath.Dir(path)
	if dir == folder {
		return true
	}
	a, err := filepath.Abs(dir)
	if err != nil {
		return false
	}
	b, err := filepath.Abs(folder)
	if err != nil {
		return false
	}
	return a == b
}

// source says where the posts come from.
func (w *work) source(set *settings) (content.Source, error) {
	src, _, err := w.sourceFrom(set)
	return src, err
}

// sourceFrom is source, and also says which source the folder came from:
// argument, BAUMKUCHEN_POSTS, settings, default or bundle.
func (w *work) sourceFrom(set *settings) (content.Source, string, error) {
	folder, inside, from, err := w.postsWhere(set)
	if err != nil {
		return nil, from, err
	}
	if !inside {
		return content.NewDir(folder), from, nil
	}
	files, err := w.bundledContent()
	if err != nil {
		return nil, from, err
	}
	if files == nil {
		return nil, from, errors.New(
			"no posts: name a folder with `baumkuchen serve FOLDER`, or set BAUMKUCHEN_POSTS")
	}
	return content.NewFS(files, bundle.Root), "bundle", nil
}

// site makes the site a command works on: the settings, the posts, and the
// files the pages are made from.
//
// The running server watches the writing, so that an edited post refreshes
// the browser by itself. The --dev flag adds the files on disk and the errors
// in full.
func (w *work) site(drafts bool) (*blog.Site, error) {
	set, err := w.settings()
	if err != nil {
		return nil, err
	}
	src, err := w.source(set)
	if err != nil {
		return nil, err
	}
	templateFS, staticFS, err := w.files()
	if err != nil {
		return nil, err
	}
	bundled, err := w.bundledContent()
	if err != nil {
		return nil, err
	}
	// the picture on the tab is read from where it was named: the folder of
	// the settings file, the working folder, or the inside of the program
	icon, iconName := set.favicon(bundled)
	w.say("the settings come from %s", set.from)
	w.say("the posts come from %s", src.Label())
	return blog.New(blog.Config{
		Content:       src,
		Templates:     templateFS,
		Static:        staticFS,
		Image:         set.file.Image,
		URL:           set.file.URL,
		Base:          set.file.Base,
		Links:         set.file.Links,
		Robots:        set.file.Robots,
		AITraining:    set.file.AITraining,
		LLMS:          set.file.LLMS,
		Title:         set.file.Title,
		Heading:       set.file.Heading,
		Lang:          set.file.Lang,
		Author:        set.file.Author,
		Description:   set.file.Description,
		Favicon:       iconName,
		FaviconSource: icon,
		LiveReload:    w.watching(),
		DevFiles:      w.dev(),
		HideDrafts:    !drafts,
		DevErrors:     w.dev(),
		Info:          w.info,
		Warn:          w.warning,
	})
}

// files gives the templates and the stylesheet the pages are made from.
//
// They are the ones built into the program, so a copy of it stands on its
// own. The --dev flag asks for the ones on disk instead, so that a change to
// a template or to the stylesheet shows up without a build.
//
// The program does not guess: a folder that happens to hold a templates
// folder is not a reason to read from disk. The flag is asked for, or the
// templates come from inside the program.
func (w *work) files() (templates, static fs.FS, err error) {
	if w.dev() {
		if _, err := os.Stat(filepath.Join("templates", "layout.html")); err != nil {
			return nil, nil, fmt.Errorf("--dev: there are no templates/layout.html here")
		}
		return os.DirFS("."), os.DirFS("."), nil
	}
	return fs.FS(templateFiles), fs.FS(staticFiles), nil
}

// watching says whether an open browser is told when the writing changes.
//
// The running server watches, so that an edited post refreshes the page
// itself. The build does not watch, and writes no watcher into the pages it
// writes.
func (w *work) watching() bool { return w.cmd.name == "serve" }

// dev says whether the development mode was asked for.
func (w *work) dev() bool { return w.cmd.bool("dev") }

// addr gives the address the server listens on: the flag, then the settings,
// then the default in the code.
func (w *work) addr(set *settings) string {
	if v, ok := w.cmd.text("addr"); ok {
		return v
	}
	if set.file.Addr != "" {
		return set.file.Addr
	}
	return blog.Defaults().Addr
}

// outFolder gives the folder the built site is written into: the flag, then
// the settings, then the default in the code.
func (w *work) outFolder(set *settings) string {
	if v, ok := w.cmd.text("out"); ok {
		return v
	}
	if set.file.Dist != "" {
		return set.resolve(set.file.Dist)
	}
	return blog.Defaults().Dist
}

// checkNamedOut refuses a folder the settings name that a clean must never
// reach: the root of the disk, the home folder, or the folder the settings
// file is in. The old Makefile made the same refusal for DIST.
func checkNamedOut(out, settingsDir string) error {
	o, err := resolvePath(out)
	if err != nil {
		return err
	}
	bad := []string{string(filepath.Separator)}
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		bad = append(bad, home)
	}
	if settingsDir != "" {
		bad = append(bad, settingsDir)
	}
	for _, b := range bad {
		if r, err := resolvePath(b); err == nil && r == o {
			return usagef("refusing to clean %s: the settings name it as the folder "+
				"for the site, and it is not a build folder", o)
		}
	}
	return nil
}

// serve answers on an address until it cannot.
func (w *work) serve() error {
	set, err := w.settings()
	if err != nil {
		return err
	}
	addr := w.addr(set)
	// the address is looked at before the writing is read, so a mistake in it
	// is the first thing the writer hears about
	if err := checkAddr(addr); err != nil {
		return err
	}
	drafts := w.drafts(addr)
	site, err := w.site(drafts)
	if err != nil {
		return err
	}
	published, draftCount, incomplete := site.Counts()
	for _, p := range site.Incomplete() {
		w.warn("no depth %-28s missing: %s", p.Slug, strings.Join(p.Missing, ", "))
	}
	w.say("%d published, %d draft(s), %d without a depth",
		published, draftCount, incomplete)

	// the socket is opened before anything is said, so the address that is
	// printed is the address the site answers on
	ln, err := site.Listen(addr)
	if err != nil {
		return listenError(addr, err)
	}
	defer ln.Close()
	url := siteURL(ln.Addr())
	fmt.Fprintf(w.out, "the blog is on %s\n", url)
	if w.cmd.bool("open") {
		if err := openInBrowser(url); err != nil {
			w.warn("open a browser: %v", err)
		}
	}
	return site.ServeOn(ln)
}

// checkAddr says whether the address can be listened on.
//
// An address without a port in it is a mistake the writer can fix in one
// step, so it is named, and the two forms that work are given. A port that
// is not a number is the same mistake in the other half of the address.
//
// The check is made before the socket is opened, so the message comes
// before anything else is said about the site.
func checkAddr(addr string) error {
	_, port, err := net.SplitHostPort(addr)
	if err == nil {
		if _, perr := strconv.Atoi(port); perr != nil {
			return usagef("the port in %s is not a number: use :8080 or 127.0.0.1:8080", addr)
		}
		return nil
	}
	if isNumber(addr) {
		return usagef("the address %s has no port in it: use :%s or 127.0.0.1:%s",
			addr, addr, addr)
	}
	return usagef("the address %s has no port in it: use :8080 or 127.0.0.1:8080", addr)
}

// isNumber says whether a word is a number.
func isNumber(word string) bool {
	_, err := strconv.Atoi(word)
	return err == nil
}

// drafts says whether the drafts are shown.
//
// They are shown on the loopback address, where only this machine answers, and
// they are held back anywhere else, where anyone can. The --drafts and
// --no-drafts flags say so either way.
func (w *work) drafts(addr string) bool {
	if w.cmd.bool("drafts") {
		return true
	}
	if w.cmd.bool("no-drafts") {
		return false
	}
	return loopback(addr)
}

// loopback says whether an address is one only this machine answers on.
func loopback(addr string) bool {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		host = addr
	}
	host = strings.ToLower(strings.Trim(host, "[]"))
	switch host {
	case "", "0.0.0.0", "::":
		return false
	case "localhost", "127.0.0.1", "::1":
		return true
	}
	if ip := net.ParseIP(host); ip != nil {
		return ip.IsLoopback()
	}
	return false
}

// siteURL gives the address to show, in the form a browser can open.
func siteURL(addr net.Addr) string {
	host, port, err := net.SplitHostPort(addr.String())
	if err != nil {
		return "http://" + addr.String()
	}
	switch host {
	case "", "0.0.0.0", "::":
		host = "localhost"
	}
	return "http://" + net.JoinHostPort(host, port)
}

// listenError says the address could not be opened.
//
// The wording of the operating system is not the same everywhere: on Linux it
// says "address already in use", and on Windows it says "only one usage of
// each socket address". Both mean that the port is taken.
func listenError(addr string, err error) error {
	if !addrInUse(err) {
		return err
	}
	return fmt.Errorf("%s is already taken: %w", addr, err)
}

// addrInUse says whether the error is the one that means the port is taken.
func addrInUse(err error) bool {
	if errors.Is(err, syscall.EADDRINUSE) {
		return true
	}
	text := strings.ToLower(err.Error())
	return strings.Contains(text, "address already in use") ||
		strings.Contains(text, "only one usage of each socket address")
}

// openInBrowser opens a page in a browser, when there is one to open it.
func openInBrowser(url string) error {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", url)
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	default:
		cmd = exec.Command("xdg-open", url)
	}
	return cmd.Start()
}

// build writes the static site.
//
// The output folder and the writing folder are checked against each other
// before anything is written or removed: the site and the writing are
// different things, and a build must not put one inside the other.
func (w *work) build() error {
	set, err := w.settings()
	if err != nil {
		return err
	}
	out := w.outFolder(set)
	if _, flagged := w.cmd.text("out"); !flagged {
		if err := checkNamedOut(out, set.dir); err != nil {
			return err
		}
	}
	posts, inside, err := w.postsFolder(set)
	if err != nil {
		return err
	}
	if !inside {
		if err := checkBuildPaths(out, posts); err != nil {
			return err
		}
	}
	drafts := w.cmd.bool("drafts")
	site, err := w.site(drafts)
	if err != nil {
		return err
	}
	if w.cmd.bool("clean") {
		if err := blog.CleanBuild(out); err != nil {
			return err
		}
	}
	n, err := site.ExportWith(out, drafts)
	if err != nil {
		return fmt.Errorf("build: %w", err)
	}
	if w.cmd.bool("no-manifest") {
		if err := blog.RemoveManifest(out); err != nil {
			return fmt.Errorf("build: %w", err)
		}
	}
	published, draftCount, incomplete := site.Counts()
	fmt.Fprintf(w.out, "%d published post(s), %d draft(s), %d without a depth\n",
		published, draftCount, incomplete)
	fmt.Fprintf(w.out, "%d file(s) written to %s\n", n, out)
	return nil
}

// bundle writes one file with the program and the posts inside it.
func (w *work) bundle() error {
	out, _ := w.cmd.text("out")
	if out == "" {
		return usagef("bundle: say where to write it: --out FILE")
	}
	set, err := w.settings()
	if err != nil {
		return err
	}
	// the settings travel with the bundle, which has no --url to add later
	if err := blog.ValidURL(set.file.URL); err != nil {
		return err
	}
	if err := blog.ValidLLMS(set.file.URL, set.file.LLMS); err != nil {
		return fmt.Errorf("bundle: %w", err)
	}
	folder, cleanup, err := w.bundleFolder(set)
	if err != nil {
		return err
	}
	defer cleanup()
	if err := hasMarkdown(folder); err != nil {
		return err
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	// The bundle already carries every visible file beside the posts.
	if _, err := blog.ReadTouchIcon(content.NewDir(folder)); err != nil {
		return err
	}
	extra := map[string][]byte{bundle.Root + "/" + settingsName: set.bytes}
	// the picture on the tab travels inside the program as well
	icon, iconName, err := w.bundleIcon(set)
	if err != nil {
		return err
	}
	if iconName != "" {
		extra[bundle.Root+"/"+iconName] = icon
		raw, err := blog.WithFavicon(set.bytes, iconName)
		if err != nil {
			return err
		}
		extra[bundle.Root+"/"+settingsName] = raw
	}
	n, err := bundle.WriteWith(exe, out, folder, extra)
	if err != nil {
		return err
	}
	fmt.Fprintf(w.out, "%d file(s) from %s are inside %s\n", n, folder, out)
	return nil
}

// bundleIcon gives the picture on the tab, and the name it has inside the
// program.
//
// The settings name a picture on the disk of the writer, or one that is
// inside the program when the settings are inside it. A bundle travels, so
// the picture travels with it: it is put inside, and the settings that go
// inside are changed to name the picture that is there.
//
// The picture is read from where it was named: the folder of the settings
// file, the working folder, or the inside of the program.
//
// A picture that is not there is a mistake, and it is named.
func (w *work) bundleIcon(set *settings) ([]byte, string, error) {
	source, name := set.favicon(w.bundled)
	if name == "" {
		return nil, "", nil
	}
	if _, err := blog.FaviconName(name); err != nil {
		return nil, "", err
	}
	if source == nil {
		return nil, "", fmt.Errorf("the favicon %s is not there", name)
	}
	data, err := source.Read(name)
	if err != nil {
		return nil, "", fmt.Errorf("the favicon %s is not there: %w", name, err)
	}
	// the program reads the picture again where it is carried, and refuses a
	// picture that is not the one its name promises: so the bundle refuses
	// it first, and no program is made that would not run
	inside, err := blog.CheckFavicon(name, data)
	if err != nil {
		return nil, "", err
	}
	return data, inside, nil
}

// bundleFolder gives the folder the posts are read from, for the bundle
// command.
//
// The posts inside the program are written out to a temporary folder first,
// so that a bundle of a bundle carries one set of content and not two.
func (w *work) bundleFolder(set *settings) (string, func(), error) {
	folder, inside, err := w.postsFolder(set)
	if err != nil {
		return "", func() {}, err
	}
	if !inside {
		return folder, func() {}, nil
	}
	files, err := w.bundledContent()
	if err != nil {
		return "", func() {}, err
	}
	if files == nil {
		return "", func() {}, errors.New(
			"no posts to put inside: name a folder, or set BAUMKUCHEN_POSTS")
	}
	dir, err := os.MkdirTemp("", "baumkuchen-bundle-")
	if err != nil {
		return "", func() {}, err
	}
	cleanup := func() { _ = os.RemoveAll(dir) }
	if err := copyOut(files, bundle.Root, dir); err != nil {
		cleanup()
		return "", func() {}, err
	}
	return dir, cleanup, nil
}

// copyOut writes the files of a file set into a folder.
func copyOut(files fs.FS, root, dir string) error {
	return fs.WalkDir(files, root, func(name string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel := strings.TrimPrefix(name, root+"/")
		if rel == name {
			return nil // the root of the set itself
		}
		target := filepath.Join(dir, filepath.FromSlash(rel))
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		data, err := fs.ReadFile(files, name)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(target, data, 0o644); err != nil {
			return err
		}
		// the time of the file goes with it: a post with no date of its own
		// is dated by that time, and a bundle of a bundle must date it the
		// same. A file carried without a time keeps the time of the copy.
		if info, err := d.Info(); err == nil && !info.ModTime().IsZero() {
			return os.Chtimes(target, info.ModTime(), info.ModTime())
		}
		return nil
	})
}

// hasMarkdown says whether a folder holds any markdown. A bundle of nothing
// is not a bundle.
func hasMarkdown(folder string) error {
	files, err := content.NewDir(folder).List()
	if err != nil {
		return err
	}
	if len(files) == 0 {
		return fmt.Errorf("%s holds no markdown: there is nothing to put inside", folder)
	}
	return nil
}

// check says what is wrong with the posts.
func (w *work) check() error {
	site, err := w.site(true)
	if err != nil {
		return err
	}
	report := site.Check()
	if w.cmd.bool("json") {
		enc := json.NewEncoder(w.out)
		enc.SetIndent("", "  ")
		if err := enc.Encode(report); err != nil {
			return err
		}
	} else {
		writeReport(w.out, report)
	}
	if report.Errors > 0 {
		return errQuiet
	}
	if w.cmd.bool("strict") && report.Warnings > 0 {
		return errQuiet
	}
	return nil
}

// writeReport gives the report as text: the counts, then every finding.
func writeReport(w io.Writer, report blog.Report) {
	fmt.Fprintf(w, "%d published post(s), %d draft(s), %d without a depth\n",
		report.Published, report.Drafts, report.Incomplete)
	for _, f := range report.Findings {
		fmt.Fprintf(w, "%s: %s\n", f.Level, findingText(f))
	}
	fmt.Fprintf(w, "%d error(s), %d warning(s)\n", report.Errors, report.Warnings)
}

// findingText gives the message of a finding for the text report, with the
// file it is about in front, so two files with the same words wrong are told
// apart. A message that already begins with its file is left as it is. The
// JSON message is not changed.
func findingText(f blog.Finding) string {
	if f.File == "" || strings.HasPrefix(f.Message, f.File+":") {
		return f.Message
	}
	return f.File + ": " + f.Message
}

// version says which build this is.
func (w *work) version() error {
	fmt.Fprintln(w.out, versionLine())
	return nil
}
