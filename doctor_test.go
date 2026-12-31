package main

import (
	"bytes"
	"encoding/json"
	"image"
	"image/png"
	"os"
	"strings"
	"testing"
)

func doctorFolder(t *testing.T) {
	t.Helper()
	t.Chdir(t.TempDir())
	t.Setenv("BAUMKUCHEN_POSTS", "")
}

func runDoctor(t *testing.T, code int, args ...string) string {
	t.Helper()
	var out, log bytes.Buffer
	got := run(append([]string{"doctor"}, args...), &out, &log)
	if got != code || code != 2 && log.Len() != 0 {
		t.Fatalf("exit %d, want %d\n%s%s", got, code, log.String(), out.String())
	}
	return out.String()
}

func doctorJSON(t *testing.T, code int, args ...string) doctorReport {
	t.Helper()
	body := runDoctor(t, code, append(args, "--json")...)
	if !strings.HasPrefix(body, "{\n  \"schema\": 1,") {
		t.Fatalf("schema must come first: %s", body)
	}
	var r doctorReport
	if err := json.Unmarshal([]byte(body), &r); err != nil {
		t.Fatal(err)
	}
	return r
}

func (r doctorReport) want(t *testing.T, name, level, message string) {
	t.Helper()
	for _, item := range r.Items {
		if item.Name == name {
			if item.Level != level || !strings.Contains(item.Message, message) {
				t.Errorf("got %+v, want %s containing %q", item, level, message)
			}
			return
		}
	}
	t.Errorf("missing %s", name)
}

func TestDoctorGolden(t *testing.T) {
	golden, err := os.ReadFile("testdata/doctor.golden")
	if err != nil {
		t.Fatal(err)
	}
	doctorFolder(t)
	write(t, "blog/baumkuchen.yml", "title: Ada writes\nposts: posts\nurl: https://example.org/\nbase: /my blog\nlinks: slash\nllms: true\nimage: cover.png\n")
	write(t, "blog/posts/one.md", starterPost)
	write(t, "blog/posts/_drafts/two.md", starterPost)
	write(t, "blog/posts/favicon.svg", "<svg/>")
	var pic bytes.Buffer
	if err := png.Encode(&pic, image.NewRGBA(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	write(t, "blog/posts/images/cover.png", pic.String())
	got := strings.Replace(runDoctor(t, 0, "blog"), versionLine(), "VERSION", 1)
	if got != string(golden) {
		t.Errorf("unexpected report:\n%s", got)
	}
	r := doctorJSON(t, 0, "blog")
	if r.Errors != 0 || r.Warnings != 0 || len(r.Items) != 24 {
		t.Errorf("unexpected report: %+v", r)
	}
	if _, err := os.Stat("blog/dist"); !os.IsNotExist(err) {
		t.Error("doctor created a build folder")
	}
}

func TestDoctorDefaults(t *testing.T) {
	doctorFolder(t)
	write(t, "writing/one.md", starterPost)
	t.Setenv("BAUMKUCHEN_POSTS", "writing")
	r := doctorJSON(t, 0)
	r.want(t, "settings", "ok", "the defaults in the program")
	r.want(t, "posts", "ok", "writing (BAUMKUCHEN_POSTS)")
	r.want(t, "favicon", "warning", "not found")
	r.want(t, "share image", "off", "")
	r.want(t, "title", "ok", "(default)")
	r.want(t, "feed.xml", "off", "no url")
	if r.Warnings != 1 || r.Errors != 0 {
		t.Fatal(r)
	}
	runDoctor(t, 2, "--out", "out")
}

func TestDoctorBadSettings(t *testing.T) {
	doctorFolder(t)
	write(t, "writing/one.md", starterPost)
	write(t, "writing/favicon.svg", "<svg/>")
	for body, message := range map[string]string{
		"title: [":    "line",
		"tiitle: Ada": "unknown setting tiitle",
	} {
		write(t, "bad.yml", body)
		r := doctorJSON(t, 1, "--config", "bad.yml", "writing")
		r.want(t, "settings", "error", message)
		r.want(t, "posts", "ok", "1 published")
		r.want(t, "favicon", "ok", "favicon.svg")
		r.want(t, "server", "skip", unreadSettings)
		if r.Errors != 1 || len(r.Items) != 24 {
			t.Error(r)
		}
	}
}

func TestDoctorMissingPosts(t *testing.T) {
	doctorFolder(t)
	write(t, settingsName, "posts: missing\nimage: cover.jpg\nfavicon: icon.svg\naddr: :8080\n")
	write(t, "icon.svg", "<svg/>")
	write(t, "dist/.baumkuchen-build", "")
	r := doctorJSON(t, 1)
	r.want(t, "posts", "error", "missing")
	r.want(t, "share image", "skip", noSource)
	r.want(t, "favicon", "ok", "icon.svg")
	r.want(t, "output", "ok", "build found")
	r.want(t, "server", "ok", "drafts hidden")
}

func TestDoctorReportsBothPictures(t *testing.T) {
	doctorFolder(t)
	write(t, settingsName, "favicon: icon.png\nimage: cover.jpg\n")
	write(t, "posts/one.md", starterPost)
	body := runDoctor(t, 1)
	for _, want := range []string{"icon.png", "cover.jpg", "2 errors, 0 warnings"} {
		if !strings.Contains(body, want) {
			t.Errorf("missing %q in %s", want, body)
		}
	}
	write(t, "icon.png", "<svg/>")
	write(t, "posts/images/cover.jpg", "text")
	write(t, "posts/apple-touch-icon.png", "text")
	r := doctorJSON(t, 1)
	r.want(t, "favicon", "error", "does not read")
	r.want(t, "share image", "warning", "not a PNG")
	r.want(t, "touch icon", "error", "not a valid PNG")
}

func TestDoctorValues(t *testing.T) {
	doctorFolder(t)
	write(t, "posts/favicon.svg", "<svg/>")
	write(t, settingsName, "robots: maybe\nai_training: bad\nlang: '!'\nlinks: x\nurl: bad\naddr: wrong\n")
	r := doctorJSON(t, 1)
	for _, name := range []string{"robots", "ai_training", "lang", "links", "url", "server"} {
		r.want(t, name, "error", "")
	}
	write(t, settingsName, "base: /blog\nrobots: block\nai_training: block\nllms: true\n")
	r = doctorJSON(t, 1)
	r.want(t, "robots", "warning", "host root")
	r.want(t, "ai_training", "warning", "host root")
	r.want(t, "llms.txt", "error", "requires url")
}

func TestDoctorBundle(t *testing.T) {
	doctorFolder(t)
	cmd, err := readArgs([]string{"doctor", "--json"})
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	w := work{cmd: cmd, out: &out, bundled: carried("title: Inside", map[string]string{"one.md": starterPost})}
	if err := w.doctor(); err != nil {
		t.Fatal(err)
	}
	var r doctorReport
	if err := json.Unmarshal(out.Bytes(), &r); err != nil {
		t.Fatal(err)
	}
	r.want(t, "program", "ok", "bundle")
	r.want(t, "settings", "ok", "inside the program")
	r.want(t, "posts", "ok", "(bundle): 1 published")
}

func TestDoctorIndependentErrors(t *testing.T) {
	doctorFolder(t)
	write(t, settingsName, "title: [")
	r := doctorJSON(t, 1, "missing")
	r.want(t, "settings", "error", "line")
	r.want(t, "posts", "error", "missing")
	r.want(t, "favicon", "skip", noSource)
	if r.Errors != 2 || r.Warnings != 0 {
		t.Fatal(r)
	}
}

func TestDoctorBlockedCrawlers(t *testing.T) {
	doctorFolder(t)
	write(t, settingsName, "posts: writing\nurl: https://example.org\nrobots: block\nllms: true\n")
	write(t, "writing/favicon.svg", "<svg/>")
	r := doctorJSON(t, 0)
	r.want(t, "posts", "ok", "writing (settings)")
	r.want(t, "sitemap.xml", "off", "robots")
	r.want(t, "feed.xml", "ok", "on")
	r.want(t, "llms.txt", "off", "robots")
}

func TestDoctorPostsSource(t *testing.T) {
	doctorFolder(t)
	write(t, "blog/baumkuchen.yml", "posts: writing\n")
	write(t, "blog/writing/one.md", starterPost)
	r := doctorJSON(t, 0, "blog")
	r.want(t, "posts", "ok", "blog/writing (settings)")

	write(t, "blog/baumkuchen.yml", "posts: missing\n")
	r = doctorJSON(t, 1, "blog")
	for _, item := range r.Items {
		if item.Name == "posts" && strings.HasPrefix(item.Message, "argument:") {
			t.Errorf("blames the argument: %s", item.Message)
		}
	}
	r.want(t, "posts", "error", "posts setting names")

	os.Remove("blog/baumkuchen.yml")
	write(t, "blog/posts/one.md", starterPost)
	r = doctorJSON(t, 0, "blog/posts")
	r.want(t, "posts", "ok", "(argument)")

	write(t, "baumkuchen.yml", "title: x\n")
	write(t, "posts/one.md", starterPost)
	r = doctorJSON(t, 0)
	r.want(t, "posts", "ok", "posts (default)")

	write(t, "baumkuchen.yml", "posts: posts\n")
	r = doctorJSON(t, 0)
	r.want(t, "posts", "ok", "posts (settings)")
}
