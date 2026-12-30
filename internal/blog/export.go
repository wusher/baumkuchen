package blog

import (
	"bytes"
	"errors"
	"fmt"
	"html"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// export writes the whole site into dir as plain files, and gives the number
// of files it wrote. A draft never reaches it, and neither does a file that
// carries no depth.
//
// The URLs are the ones the server serves: a post lands at
// dir/post/<slug>/index.html, so /post/<slug> works on a static host that maps it
// to the folder; with links set to slash the links end with a slash, for a
// host that does not. The folder is made if it is not there, and a file that is
// already there is written over. Removing an old build stays a separate,
// deliberate step, except for stale optional files and the pages of posts
// that are drafts now, because those pages would still be served.
//
// A tag page is written to dir/tag/<tag>/index.html for each distinct,
// non-empty tag of the exported posts, with the posts and order the server
// gives. A tag with a slash or backslash, or "." or "..", is skipped with a
// warning, and the server answers 404 for it. Stale tag pages: a public build
// removes the page of a tag that only drafts carry now (the manifest names it,
// as for a draft's post page; one it does not name refuses the build). The page
// of a tag no post carries at all is left, as the page of a deleted post is;
// a clean removes it.
// ExportWith writes the whole site into dir as plain files, with the drafts
// in it when drafts is true.
//
// The build leaves a manifest behind: the list of the files it wrote, so that
// a clean can remove those files and nothing else.
func (s *Site) ExportWith(dir string, drafts bool) (n int, exportErr error) {
	// a manifest that is not a plain file is refused before anything is
	// written, not after the whole site is
	if err := checkManifestFile(dir); err != nil {
		return 0, err
	}
	sitemap, err := s.sitemap()
	if err != nil {
		return 0, err
	}
	feed, err := s.feed()
	if err != nil {
		return 0, err
	}
	posts := s.store.Published()
	if drafts {
		posts = s.store.Index()
	} else if err := s.removeStaleDraftPages(dir); err != nil {
		return 0, err
	}
	// written holds the files this build wrote, relative to dir.
	var written []string

	// note gives back the name of a file the build wrote.
	note := func(path string) {
		rel, err := filepath.Rel(dir, path)
		if err != nil {
			return
		}
		written = append(written, filepath.ToSlash(rel))
	}

	// Read share picture sizes from the finished files, after resizing.
	n, err = s.exportPictures(dir, note)
	if err != nil {
		return n, err
	}
	builtMedia := os.DirFS(filepath.Join(dir, "media"))
	write := func(path, name string, data pageData) error {
		data.builtMedia = builtMedia
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return err
		}
		var page bytes.Buffer
		if err := s.renderTo(&page, name, data); err != nil {
			return err
		}
		if err := os.WriteFile(path, withLinks(page.Bytes(), s.base, s.links == LinksSlash), 0o644); err != nil {
			return err
		}
		note(path)
		n++
		return nil
	}

	pinned, rest := splitPinned(posts)
	if err := write(filepath.Join(dir, "index.html"), "index.html",
		pageData{Path: "/", Title: s.title, Pinned: pinned, Posts: rest}); err != nil {
		return n, err
	}
	if err := write(filepath.Join(dir, "404.html"), "404.html",
		pageData{Title: "Not here"}); err != nil {
		return n, err
	}
	// Until the manifest is saved, a clean cannot remove new optional files.
	// On failure, undo those writes and put back any files the writer had.
	var undo []func() error
	defer func() {
		if exportErr == nil {
			return
		}
		for _, restore := range undo {
			if err := restore(); err != nil {
				exportErr = errors.Join(exportErr, err)
			}
		}
	}()
	writeFile := func(name string, body []byte) error {
		if body == nil {
			return s.removeStaleFile(dir, name)
		}
		restore, err := writeOptionalFile(dir, name, body)
		if restore != nil {
			undo = append(undo, restore)
		}
		if err != nil {
			return err
		}
		note(filepath.Join(dir, name))
		n++
		return nil
	}
	if s.origin == "" {
		s.say("no url set, skipping sitemap.xml")
	}
	if err := writeFile("sitemap.xml", sitemap); err != nil {
		return n, err
	}
	if err := writeFile("feed.xml", feed); err != nil {
		return n, err
	}
	llms, err := s.llmsText()
	if err != nil {
		return n, err
	}
	if err := writeFile("llms.txt", llms); err != nil {
		return n, err
	}
	if err := writeFile("robots.txt", s.robotsText(sitemap != nil)); err != nil {
		return n, err
	}
	webmanifest, err := s.makeWebmanifest(s.base)
	if err != nil {
		return n, err
	}
	if err := writeFile(webmanifestName, webmanifest); err != nil {
		return n, err
	}
	if err := writeFile(touchIconName, s.touchIcon.data); err != nil {
		return n, err
	}
	for _, name := range []string{"favicon.svg", "favicon.png", "favicon.ico"} {
		var data []byte
		if name == s.favicon.name {
			data = s.favicon.data
		}
		if err := writeFile(name, data); err != nil {
			return n, err
		}
	}
	for _, p := range posts {
		path := filepath.Join(dir, "post", p.Slug, "index.html")
		if err := write(path, "post.html", pageData{Path: PostPath(p.Slug), Title: p.Title, Post: p, Color: p.Color}); err != nil {
			return n, fmt.Errorf("%s: %w", p.Slug, err)
		}
	}

	// one page for each distinct tag the exported posts carry, with the
	// content the server gives at /tag/<tag>
	for _, tag := range exportTags(posts, s.warnf) {
		var match []*Post
		for _, p := range posts {
			if p.Tag == tag {
				match = append(match, p)
			}
		}
		tp, tr := splitPinned(match)
		path := filepath.Join(dir, "tag", tag, "index.html")
		if err := write(path, "index.html", pageData{Pinned: tp, Posts: tr}.withTag(tag)); err != nil {
			return n, fmt.Errorf("tag %s: %w", tag, err)
		}
	}

	// the stylesheet and the script, out of the files built into the binary
	assets, err := fs.Sub(s.static, "static")
	if err != nil {
		return n, err
	}
	err = fs.WalkDir(assets, ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := fs.ReadFile(assets, name)
		if err != nil {
			return err
		}
		if name == "style.css" {
			s.templatesMu.RLock()
			b = s.assets.css
			s.templatesMu.RUnlock()
		}
		out := filepath.Join(dir, "static", filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(out, b, 0o644); err != nil {
			return err
		}
		note(out)
		n++
		return nil
	})
	if err != nil {
		return n, err
	}

	if err := writeManifest(dir, written); err != nil {
		return n, err
	}
	return n, nil
}

func (s *Site) exportPictures(dir string, note func(string)) (int, error) {
	// the pictures, which live beside the posts and are served at /media/.
	// The folder inside the images folder is walked too, so a picture in a
	// folder of its own is copied with the folder it lives in.
	var pictures int
	var before, after int64
	err := fs.WalkDir(s.media, ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil {
			// only the images folder itself being absent is optional; a
			// missing entry below it is a real failure, and is named
			if name == "." && errors.Is(err, fs.ErrNotExist) {
				return fs.SkipAll
			}
			return err
		}
		hidden := name != "." && strings.HasPrefix(d.Name(), ".")
		if d.IsDir() {
			if hidden {
				// a hidden folder is not walked, so nothing in it is published
				return fs.SkipDir
			}
			return nil
		}
		if hidden {
			return nil
		}
		data, err := fs.ReadFile(s.media, name)
		if err != nil {
			return fmt.Errorf("picture %s: %w", name, err)
		}
		src, dst, err := optimizeImageBytes(data, filepath.Join(dir, "media", filepath.FromSlash(name)))
		if err != nil {
			return fmt.Errorf("picture %s: %w", name, err)
		}
		before += src
		after += dst
		pictures++
		note(filepath.Join(dir, "media", filepath.FromSlash(name)))
		return nil
	})
	if err != nil {
		return pictures, err
	}
	// a site with no picture is not an error: there is nothing to copy, and
	// the build is still a build, so it still leaves its list behind
	if before > 0 {
		s.say("%d picture(s), %d KB written of %d KB, %d%% saved",
			pictures, after/1024, before/1024, 100-after*100/before)
	}
	return pictures, nil
}

// safeTag says whether a tag can be one folder under tag/. A tag with a slash
// or a backslash, or a tag that is "." or "..", would put the page outside
// that folder or on another tag's page, so it has no page: the export skips it
// with a warning, and the server answers 404 for it, so both agree.
func safeTag(tag string) bool {
	return tag != "" && tag != "." && tag != ".." &&
		!strings.ContainsAny(tag, "/\\\x00")
}

// exportTags gives the distinct tags, in the order first met, that have a page.
// An empty tag has none, and an unsafe tag is skipped. Only the build warns.
func exportTags(posts []*Post, warnf func(string, ...any)) []string {
	seen := map[string]bool{}
	var tags []string
	for _, p := range posts {
		if p.Tag == "" || seen[p.Tag] {
			continue
		}
		seen[p.Tag] = true
		if !safeTag(p.Tag) {
			if warnf != nil {
				warnf("tag %q has no page: it is not one safe folder name (%s)", p.Tag, p.File)
			}
			continue
		}
		tags = append(tags, p.Tag)
	}
	return tags
}

// writeOptionalFile returns an undo step even if the write only partly succeeds.
func writeOptionalFile(dir, name string, body []byte) (func() error, error) {
	path := filepath.Join(dir, name)
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err == nil {
		_, writeErr := f.Write(body)
		return func() error { return os.Remove(path) }, firstError(writeErr, f.Close())
	}
	if !os.IsExist(err) {
		return nil, err
	}
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		// A link is replaced without following it; a failed export puts
		// the link back.
		target, err := os.Readlink(path)
		if err != nil {
			return nil, err
		}
		restore := func() error {
			if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
				return err
			}
			return os.Symlink(target, path)
		}
		return restore, replaceBuildFile(path, body)
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%s is not a plain file", path)
	}
	names, err := readManifest(dir)
	if err != nil && !os.IsNotExist(err) {
		return nil, err
	}
	if slices.Contains(names, name) {
		// The previous manifest already covers this file.
		return nil, replaceBuildFile(path, body)
	}
	old, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	perm := info.Mode().Perm()
	restore := func() error {
		if err := replaceBuildFile(path, old); err != nil {
			return err
		}
		return os.Chmod(path, perm)
	}
	return restore, replaceBuildFile(path, body)
}

func (s *Site) removeStaleFile(dir, name string) error {
	path := filepath.Join(dir, name)
	if _, err := os.Lstat(path); err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	names, err := readManifest(dir)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	if !slices.Contains(names, name) {
		s.warnf("leaving %s in place because the build manifest does not name it", path)
		return nil
	}
	targets, err := manifestTargets(dir, []string{name})
	if err != nil {
		return err
	}
	for _, target := range targets {
		if err := os.Remove(target); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	return nil
}

// removeStaleDraftPages keeps a public build from leaving a draft's page
// behind.
//
// A post that was published, or built with --drafts, has a page in dir. When
// the post is a draft now, that page would still be served and still hold the
// old text. A page the earlier build wrote (it is in the manifest) is removed,
// with the folders it leaves empty. A page the manifest does not name is not
// known to be the build's, so it is not removed: the build is refused, before
// anything is written, and the message says what to do.
func (s *Site) removeStaleDraftPages(dir string) error {
	published := map[string]bool{}
	for _, p := range s.store.Published() {
		published[p.Slug] = true
	}
	var stale []string
	for _, p := range s.store.Drafts() {
		if published[p.Slug] {
			continue
		}
		rel := "post/" + p.Slug + "/index.html"
		if _, err := os.Lstat(filepath.Join(dir, filepath.FromSlash(rel))); err == nil {
			stale = append(stale, rel)
		}
	}
	// a tag that only drafts carry has a page the same way, and the page lists
	// the drafts
	publishedTag := map[string]bool{}
	for _, p := range s.store.Published() {
		publishedTag[p.Tag] = true
	}
	for _, p := range s.store.Drafts() {
		if p.Tag == "" || publishedTag[p.Tag] || !safeTag(p.Tag) {
			continue
		}
		publishedTag[p.Tag] = true // once only
		rel := "tag/" + p.Tag + "/index.html"
		if _, err := os.Lstat(filepath.Join(dir, filepath.FromSlash(rel))); err == nil {
			stale = append(stale, rel)
		}
	}
	if len(stale) == 0 {
		return nil
	}
	known := map[string]bool{}
	if names, err := readManifest(dir); err == nil {
		for _, name := range names {
			known[filepath.ToSlash(name)] = true
		}
	}
	var unknown []string
	for _, rel := range stale {
		if !known[rel] {
			unknown = append(unknown, rel)
		}
	}
	if len(unknown) > 0 {
		return fmt.Errorf("%s holds the page of a draft that the build did not write (%s): "+
			"nothing was written. Remove that file, or run the build with --clean "+
			"if the whole folder is an old build, so the draft is not served",
			dir, strings.Join(unknown, ", "))
	}
	targets, err := manifestTargets(dir, stale)
	if err != nil {
		return err
	}
	var folders []string
	for _, target := range targets {
		if err := os.Remove(target); err != nil && !os.IsNotExist(err) {
			return err
		}
		folders = append(folders, filepath.Dir(target))
	}
	return removeEmptyFolders(filepath.Clean(dir), folders)
}

// CleanBuild removes the files of an earlier build, and leaves everything
// else where it is.
//
// The build leaves a manifest behind: the list of the files it wrote. The
// clean removes those files, and the folders they leave empty. A file that
// is not in the manifest is the writer's own, and stays.
//
// A folder that holds files but no manifest is not a build, and is refused
// rather than emptied: a writer who points the build at the wrong folder
// keeps everything in it.
//
// The manifest stays behind, and is empty when the clean is done. The folder
// is still a build, it holds nothing of the build's now. A second clean
// finds nothing to remove and does not fail, and a build that fails between
// the clean and the write can be cleaned again.
func CleanBuild(dir string) error {
	info, err := os.Stat(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	if !info.IsDir() {
		return fmt.Errorf("%s is not a folder", dir)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	if len(entries) == 0 {
		return nil
	}
	names, err := readManifest(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return fmt.Errorf("%s holds files but no %s: it is not a build, "+
				"so nothing was removed", dir, manifestName)
		}
		return err
	}
	// the whole list is read and checked before anything is removed, so a
	// list that cannot be trusted takes nothing with it
	targets, err := manifestTargets(dir, names)
	if err != nil {
		return err
	}
	root := filepath.Clean(dir)
	var folders []string
	for _, target := range targets {
		if err := os.Remove(target); err != nil {
			if os.IsNotExist(err) {
				continue // it was removed already
			}
			return err
		}
		folders = append(folders, filepath.Dir(target))
	}
	if err := removeEmptyFolders(root, folders); err != nil {
		return err
	}
	// the manifest stays, and is empty: the folder is still a build, and it
	// holds nothing of the build's now
	return writeManifest(dir, nil)
}

// Every link the site writes starts at the root, because that is where the
// server answers. A site published in a folder — a GitHub project page lives
// at /the-repo/ — needs that folder in front of each one.
//
// withBase reads the page as HTML, not as text: it looks at the links and
// picture addresses in each start tag, whatever their quotes, spacing or case.
// A link that starts at the root gets the folder. An address with a
// scheme, one that starts // (or /\, which a browser reads the same way: it
// belongs to another host) and one that is relative are left alone, and so is
// the text of a page — a post that shows href="/x" in a paragraph keeps it.
func withBase(page []byte, base string) []byte {
	return withLinks(page, base, false)
}

// withLinks is withBase, and with slash set it also ends a link to a post or
// a tag page with a slash, so a host that does not map /post/x to
// /post/x/index.html still finds the page. The slash goes on before the folder
// is put in front.
func withLinks(page []byte, base string, slash bool) []byte {
	if base == "" && !slash {
		return page
	}
	return rewriteLinks(page, slash, func(attr string, value []byte) []byte {
		if base == "" {
			return value
		}
		if attr == "srcset" {
			return rewriteSrcset(value, func(url []byte) []byte {
				return rebase(url, base)
			})
		}
		if pictureAttrs[attr] {
			return rebase(value, base)
		}
		return value
	})
}

func rewriteLinks(page []byte, slash bool, rewrite func(string, []byte) []byte) []byte {
	var out bytes.Buffer
	out.Grow(len(page) + 64)
	i := 0
	for i < len(page) {
		lt := bytes.IndexByte(page[i:], '<')
		if lt < 0 {
			break
		}
		lt += i
		out.Write(page[i:lt])
		i = lt
		rest := page[i:]
		switch {
		case bytes.HasPrefix(rest, []byte("<!--")):
			i += skipPast(rest, []byte("-->"), 4)
			out.Write(page[lt:i])
		case len(rest) > 1 && (rest[1] == '!' || rest[1] == '?' || rest[1] == '/'):
			i += skipPast(rest, []byte(">"), 2)
			out.Write(page[lt:i])
		case len(rest) > 1 && isLetter(rest[1]):
			var name string
			i, name = rewriteTag(&out, page, i, slash, rewrite)
			// the text inside these is not markup: leave it exactly as it is
			switch name {
			case "script", "style", "textarea", "title":
				end := indexFold(page[i:], "</"+name)
				if end < 0 {
					end = len(page) - i
				}
				out.Write(page[i : i+end])
				i += end
			}
		default:
			out.WriteByte('<')
			i++
		}
	}
	out.Write(page[i:])
	return out.Bytes()
}

// skipPast gives how far to move, from the start of b, to get past the first
// sep found at or after from. It gives len(b) when there is none.
func skipPast(b, sep []byte, from int) int {
	if from > len(b) {
		return len(b)
	}
	n := bytes.Index(b[from:], sep)
	if n < 0 {
		return len(b)
	}
	return from + n + len(sep)
}

// indexFold is strings.Index that ignores the case of ASCII letters; sub is
// lower case.
func indexFold(b []byte, sub string) int {
	for i := 0; i+len(sub) <= len(b); i++ {
		if strings.EqualFold(string(b[i:i+len(sub)]), sub) {
			return i
		}
	}
	return -1
}

func isLetter(c byte) bool { return c|0x20 >= 'a' && c|0x20 <= 'z' }

func isSpace(c byte) bool {
	return c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '\f'
}

// rewriteTag copies the start tag that begins at page[i] into out, with the
// attribute values rewritten. It gives the index just after the tag and
// the tag's name in lower case.
func rewriteTag(out *bytes.Buffer, page []byte, i int, slash bool, rewrite func(string, []byte) []byte) (int, string) {
	start := i
	i++ // the <
	for i < len(page) && !isSpace(page[i]) && page[i] != '/' && page[i] != '>' {
		i++
	}
	name := strings.ToLower(string(page[start+1 : i]))
	out.Write(page[start:i])
	for i < len(page) {
		// whitespace and stray slashes between attributes
		j := i
		for j < len(page) && (isSpace(page[j]) || page[j] == '/') {
			j++
		}
		out.Write(page[i:j])
		i = j
		if i >= len(page) {
			break
		}
		if page[i] == '>' {
			out.WriteByte('>')
			return i + 1, name
		}
		// the attribute name: a leading = belongs to the name, as in HTML
		j = i + 1
		for j < len(page) && !isSpace(page[j]) && page[j] != '/' && page[j] != '>' && page[j] != '=' {
			j++
		}
		attr := strings.ToLower(string(page[i:j]))
		out.Write(page[i:j])
		i = j
		// optional spaces, then = and the value
		j = i
		for j < len(page) && isSpace(page[j]) {
			j++
		}
		if j >= len(page) || page[j] != '=' {
			continue // no value: the spaces are written on the next turn
		}
		j++
		for j < len(page) && isSpace(page[j]) {
			j++
		}
		out.Write(page[i:j])
		i = j
		if i >= len(page) {
			break
		}
		var vstart, vend, next int
		switch q := page[i]; q {
		case '"', '\'':
			out.WriteByte(q)
			vstart = i + 1
			vend = bytes.IndexByte(page[vstart:], q)
			if vend < 0 {
				vend, next = len(page), len(page)
			} else {
				vend += vstart
				next = vend + 1
			}
		default:
			vstart = i
			vend = vstart
			for vend < len(page) && !isSpace(page[vend]) && page[vend] != '>' {
				vend++
			}
			next = vend
		}
		value := page[vstart:vend]
		if slash && attr == "href" {
			value = slashLink(value)
		}
		out.Write(rewrite(attr, value))
		if next > vend {
			out.WriteByte(page[vend])
		}
		i = next
	}
	return i, name
}

var attributeRef = regexp.MustCompile(`^&(?:#[0-9]+;?|#[xX][0-9a-fA-F]+;?|[a-zA-Z][a-zA-Z0-9]*;)`)

// attributeByte reads an ASCII character and its width in the original HTML.
// Only ASCII can separate candidates or mark a root or another host.
func attributeByte(value []byte) (byte, int) {
	if len(value) == 0 {
		return 0, 0
	}
	if value[0] == '&' {
		if ref := attributeRef.Find(value); ref != nil {
			entity := string(ref)
			// Go needs a semicolon to decode a short reference like &#9.
			// Keep the original width when stepping through the HTML.
			if ref[len(ref)-1] != ';' {
				entity += ";"
			}
			if decoded := html.UnescapeString(entity); len(decoded) == 1 {
				return decoded[0], len(ref)
			}
		}
	}
	return value[0], 1
}

// rebase puts the folder in front of a link that starts at the root. A
// browser ignores the spaces before a link, so they are kept and skipped.
func rebase(value []byte, base string) []byte {
	off := 0
	c, width := attributeByte(value)
	for isSpace(c) {
		off += width
		c, width = attributeByte(value[off:])
	}
	if c != '/' {
		return value
	}
	// Browsers remove tabs and line breaks anywhere in a URL.
	rest := value[off+width:]
	second, width := attributeByte(rest)
	for second == '\t' || second == '\n' || second == '\r' {
		rest = rest[width:]
		second, width = attributeByte(rest)
	}
	if second == '/' || second == '\\' {
		return value // another host
	}
	out := make([]byte, 0, len(value)+len(base))
	out = append(out, value[:off]...)
	out = append(out, base...)
	return append(out, value[off:]...)
}

// slashLink ends a root link of exactly /post/<one segment> or
// /tag/<one segment> with a slash, before any query or fragment. Any other
// link is given back as it is. The boundaries come from the decoded link,
// and the character references are left as they were written.
func slashLink(value []byte) []byte {
	var dec []byte
	var pos []int // the offset in value of each decoded byte
	for i := 0; i < len(value); {
		c, width := attributeByte(value[i:])
		dec = append(dec, c)
		pos = append(pos, i)
		i += width
	}
	pos = append(pos, len(value))
	off := 0
	for off < len(dec) && isSpace(dec[off]) {
		off++
	}
	v := string(dec[off:])
	rest, ok := strings.CutPrefix(v, "/post/")
	if !ok {
		rest, ok = strings.CutPrefix(v, "/tag/")
	}
	if !ok {
		return value
	}
	end := strings.IndexAny(rest, "?#")
	if end < 0 {
		end = len(rest)
	}
	if end == 0 || strings.Contains(rest[:end], "/") {
		return value
	}
	at := pos[len(dec)-len(rest)+end]
	out := make([]byte, 0, len(value)+1)
	out = append(out, value[:at]...)
	out = append(out, '/')
	return append(out, value[at:]...)
}

// cleanBase gives the folder a leading slash and no trailing one, so the
// rewriting above never doubles a slash. An empty one means the site lives at
// the root, and nothing is rewritten. Each part is escaped once, so every
// page, feed and list shows the same published path.
func cleanBase(base string) string {
	base = strings.Trim(strings.TrimSpace(base), "/")
	if base == "" {
		return ""
	}
	parts := strings.Split(base, "/")
	for i, part := range parts {
		// A valid escape is read first, so it is not escaped twice. A part
		// that is not a valid escape, such as 100%, is taken as plain text.
		if plain, err := url.PathUnescape(part); err == nil {
			part = plain
		}
		parts[i] = strings.ReplaceAll(url.PathEscape(part), "&", "%26")
	}
	return "/" + strings.Join(parts, "/")
}
