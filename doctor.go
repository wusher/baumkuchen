package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/wusher/baumkuchen/internal/blog"
	"github.com/wusher/baumkuchen/internal/content"
)

const doctorSchema = 1

type doctorReport struct {
	Schema int `json:"schema"`
	Items []doctorItem `json:"items"`
	Errors int `json:"errors"`
	Warnings int `json:"warnings"`
}

type doctorItem struct {
	Level string `json:"level"`
	Name string `json:"name"`
	Message string `json:"message"`
}

func (r *doctorReport) add(level, name, message string) {
	r.Items = append(r.Items, doctorItem{level, name, message})
	switch level {
	case "error":
		r.Errors++
	case "warning":
		r.Warnings++
	}
}

func counted(n int, word string) string {
	if n != 1 {
		word += "s"
	}
	return fmt.Sprintf("%d %s", n, word)
}

func (r *doctorReport) print(out io.Writer) {
	for _, item := range r.Items {
		line := strings.Join(strings.FieldsFunc(item.Message, func(c rune) bool { return c == '\n' || c == '\r' }), " ")
		fmt.Fprintf(out, "%-8s %-17s %s\n", item.Level, item.Name, line)
	}
	fmt.Fprintln(out, "run `baumkuchen check` for the posts")
	fmt.Fprintf(out, "%s, %s\n", counted(r.Errors, "error"), counted(r.Warnings, "warning"))
}

func (w *work) doctor() error {
	r := doctorReport{Schema: doctorSchema}
	bundled, err := w.bundledContent()
	switch {
	case err != nil:
		r.add("error", "program", versionLine()+": "+err.Error())
	case bundled != nil:
		r.add("ok", "program", versionLine()+" (bundle)")
	default:
		r.add("ok", "program", versionLine())
	}

	config, _ := w.cmd.text("config")
	set, err := findSettings(config, w.cmd.folder, bundled)
	if err != nil && set != nil {
		// Load also checks values. If the YAML read, report those errors
		// next to the settings they belong to.
		if file, decodeErr := blog.DecodeSettings(set.bytes); decodeErr == nil {
			set.file, err = file, nil
		}
	}
	if err != nil {
		r.add("error", "settings", unknownSetting.ReplaceAllString(err.Error(), "unknown setting $1"))
		set = &settings{file: blog.Defaults()}
	} else {
		r.add("ok", "settings", set.from)
	}
	src := r.posts(w, set)
	r.icons(src, set, bundled)
	if set.from == "" {
		for _, name := range []string{"share image", "title", "heading", "description", "lang", "author", "url", "base", "links", "index", "robots", "ai_training", "sitemap.xml", "feed.xml", "robots.txt", "site.webmanifest", "llms.txt", "output", "server"} {
			r.add("skip", name, unreadSettings)
		}
	} else {
		r.shareImage(src, set.file.Image)
		r.siteSettings(set)
		r.destinations(w, set, src)
	}

	if w.cmd.bool("json") {
		if err := json.NewEncoder(w.out).Encode(r); err != nil {
			return err
		}
	} else {
		r.print(w.out)
	}
	if r.Errors > 0 {
		return errQuiet
	}
	return nil
}

const unreadSettings = "the settings did not read"
const noSource = "no posts folder"

var unknownSetting = regexp.MustCompile(`field (.+?) not found in type blog\.File`)

func (r *doctorReport) posts(w *work, set *settings) content.Source {
	source := "settings"
	switch {
	case w.cmd.folder != "":
		source = "argument"
	case os.Getenv("BAUMKUCHEN_POSTS") != "":
		source = "BAUMKUCHEN_POSTS"
	case set.from == "":
		r.add("skip", "posts", unreadSettings)
		return nil
	case !set.names("posts"):
		source = "default"
	}
	src, err := w.source(set)
	if err != nil {
		r.add("error", "posts", err.Error())
		return nil
	}
	if _, inside := src.(*content.FS); inside {
		source = "bundle"
	}
	where := fmt.Sprintf("%s (%s): ", src.Label(), source)
	store := blog.NewStoreFrom(src)
	if err := store.Refresh(); err != nil {
		r.add("error", "posts", where+err.Error())
	} else {
		r.add("ok", "posts", fmt.Sprintf("%s%d published, %s", where, len(store.Published()), counted(len(store.Drafts()), "draft")))
	}
	return src
}

func (r *doctorReport) icons(src content.Source, set *settings, bundled fs.FS) {
	icon, file := set.favicon(bundled)
	if src == nil && icon == nil {
		r.add("skip", "favicon", noSource)
	} else {
		name, err := blog.InspectFavicon(src, icon, file)
		switch {
		case err != nil:
			r.add("error", "favicon", err.Error())
		case name == "":
			r.add("warning", "favicon", "not found: no favicon.svg in "+src.Label())
		default:
			if icon == nil {
				icon, file = src, name
			}
			r.add("ok", "favicon", file+" in "+icon.Label()+" ("+name+")")
		}
	}
	if src == nil {
		r.add("skip", "touch icon", noSource)
	} else if data, err := blog.ReadTouchIcon(src); err != nil {
		r.add("error", "touch icon", err.Error())
	} else if data == nil {
		r.add("off", "touch icon", "no apple-touch-icon.png")
	} else {
		r.add("ok", "touch icon", "apple-touch-icon.png in "+src.Label())
	}
}

func (r *doctorReport) shareImage(src content.Source, name string) {
	const item = "share image"
	switch {
	case name == "":
		r.add("off", item, "no image setting")
	case src == nil:
		r.add("skip", item, noSource)
	default:
		media, err := src.Media()
		if err != nil {
			r.add("error", item, err.Error())
			return
		}
		err = blog.CheckShareImage(media, name)
		switch {
		case errors.Is(err, fs.ErrNotExist):
			r.add("error", item, name+" is not in the images folder")
		case err != nil:
			r.add("warning", item, name+": "+err.Error())
		default:
			r.add("ok", item, filepath.Join(content.MediaDir, name)+" in "+src.Label())
		}
	}
}

func (r *doctorReport) siteSettings(set *settings) {
	f := set.file
	value := func(name, text string, err error) {
		if err != nil {
			r.add("error", name, err.Error())
			return
		}
		level := "ok"
		if text == "" {
			level, text = "off", "empty"
		}
		if !set.names(name) {
			text += " (default)"
		}
		if (name == "robots" || name == "ai_training") && level == "ok" && set.names(name) && strings.Trim(strings.TrimSpace(f.Base), "/") != "" {
			level = "warning"
			text += ": crawlers only read robots.txt at the host root"
		}
		r.add(level, name, text)
	}
	value("title", f.Title, nil)
	value("heading", f.Heading, nil)
	if f.Description == "" {
		r.add("ok", "description", blog.DefaultDescription+" (default)")
	} else {
		value("description", f.Description, nil)
	}
	value("lang", f.Lang, blog.ValidLang(f.Lang))
	value("author", f.Author, nil)
	urlErr, linksErr := blog.ValidURL(f.URL), blog.ValidLinks(f.Links)
	value("url", f.URL, urlErr)
	value("base", f.Base, nil)
	value("links", f.Links, linksErr)
	switch {
	case urlErr != nil || linksErr != nil:
		r.add("skip", "index", "invalid url or links")
	case f.URL == "":
		r.add("off", "index", "no url for canonical links")
	default:
		r.add("ok", "index", f.IndexURL())
	}
	robotsErr := blog.ValidRobots(f.Robots)
	value("robots", f.Robots, robotsErr)
	value("ai_training", f.AITraining, blog.ValidAITraining(f.AITraining))
	generated := func(name, reason string, invalid bool) {
		switch {
		case invalid:
			r.add("skip", name, "invalid settings")
		case reason != "":
			r.add("off", name, reason)
		default:
			r.add("ok", name, "on")
		}
	}
	blocked := f.Robots == blog.RobotsBlock
	generated("sitemap.xml", blog.SitemapOff(f.URL, blocked), urlErr != nil || robotsErr != nil)
	generated("feed.xml", blog.FeedOff(f.URL), urlErr != nil)
	r.add("ok", "robots.txt", "always written")
	r.add("ok", "site.webmanifest", "always written")
	if err := blog.ValidLLMS(f.URL, f.LLMS); err != nil {
		r.add("error", "llms.txt", err.Error())
	} else {
		generated("llms.txt", blog.LLMSOff(f.LLMS, blocked), f.LLMS && (urlErr != nil || robotsErr != nil))
	}
}

func (r *doctorReport) destinations(w *work, set *settings, src content.Source) {
	out := w.outFolder(set)
	err := checkNamedOut(out, set.dir)
	if dir, ok := src.(*content.Dir); ok && err == nil {
		err = checkBuildPaths(out, dir.Label())
	}
	switch {
	case err != nil:
		r.add("error", "output", err.Error())
	case blog.HasBuild(out):
		r.add("ok", "output", out+" (build found)")
	default:
		r.add("ok", "output", out+" (no build found)")
	}
	addr := w.addr(set)
	if err := checkAddr(addr); err != nil {
		r.add("error", "server", err.Error())
	} else if w.drafts(addr) {
		r.add("ok", "server", addr+" (drafts shown)")
	} else {
		r.add("ok", "server", addr+" (drafts hidden)")
	}
}
