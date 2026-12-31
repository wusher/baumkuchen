package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/wusher/baumkuchen/internal/blog"
)

func runSiteInit(t *testing.T, input string, want int, args ...string) (string, string) {
	t.Helper()
	in := strings.NewReader(input)
	var out, prompts strings.Builder
	code := runWith(append([]string{"init"}, args...), in, &out, &prompts)
	if code != want {
		t.Fatalf("init %v returned %d, want %d: %s", args, code, want, prompts.String())
	}
	if input == "unread" && in.Len() != len(input) {
		t.Fatal("init read from stdin")
	}
	return out.String(), prompts.String()
}

func siteFile(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func TestSiteInitDefaults(t *testing.T) {
	t.Chdir(t.TempDir())
	out, prompts := runSiteInit(t, "\n\n\n\n\n", 0, "my-blog")
	if prompts != "Site title [My blog]: Description (optional): Author (optional): Language [en]: Public address (optional): " {
		t.Errorf("questions: %q", prompts)
	}
	want := "my-blog/baumkuchen.yml\nmy-blog/posts/\nmy-blog/posts/images/\nmy-blog/posts/hello.md\n\nbaumkuchen serve my-blog --open\nbaumkuchen new my-blog/posts/my-first-post.md\nbaumkuchen doctor my-blog\n"
	if filepath.ToSlash(out) != want {
		t.Errorf("output: %q", out)
	}
	if info, err := os.Stat("my-blog/posts/images"); err != nil || !info.IsDir() {
		t.Fatalf("missing images folder: %v", err)
	}
	t.Chdir("my-blog")
	raw := siteFile(t, settingsName)
	file, err := blog.Load([]byte(raw))
	if err != nil || file.Title != "My blog" || file.Lang != "en" || file.Description != blog.DefaultDescription || file.Author != "" || file.URL != "" || file.Base != "" {
		t.Fatalf("defaults: %+v, %v", file, err)
	}
	for _, args := range [][]string{{"--yes", "."}, {"-y"}} {
		if err := os.Remove(settingsName); err != nil {
			t.Fatal(err)
		}
		out, prompts = runSiteInit(t, "unread", 0, args...)
		if prompts != "" || siteFile(t, settingsName) != raw {
			t.Errorf("%v changed defaults or asked %q", args, prompts)
		}
		if filepath.ToSlash(out) != "baumkuchen.yml\n\nbaumkuchen serve --open\nbaumkuchen new posts/my-first-post.md\nbaumkuchen doctor\n" {
			t.Errorf("output: %q", out)
		}
	}
}

func TestSiteInitAnswers(t *testing.T) {
	for _, title := range []string{`Rivers: a "short" history #1`, `- Ada's \ notes`, "A\tB\rC", "Rivers\x7f", "Rivers\u009b"} {
		t.Chdir(t.TempDir())
		runSiteInit(t, title+"\nA river blog\nAda\nde-CH\n  https://ada.github.io/my-blog/  \n", 0, "site")
		raw := siteFile(t, "site/baumkuchen.yml")
		file, err := blog.Load([]byte(raw))
		if err != nil || file.Title != title || file.Description != "A river blog" || file.Author != "Ada" || file.Lang != "de-CH" || file.URL != "https://ada.github.io" || file.Base != "/my-blog" {
			t.Fatalf("settings: %+v, %v", file, err)
		}
		if strings.ContainsAny(raw, "\t\r") {
			t.Error("unescaped control character")
		}
		lines := strings.Split(raw, "\n")
		for i, line := range strings.Split(starterSettings, "\n") {
			if strings.HasPrefix(line, "#") && (i >= len(lines) || lines[i] != line) {
				t.Errorf("changed comment %q", line)
			}
		}
	}
}

func TestSiteInitNoncharacters(t *testing.T) {
	for _, title := range []string{"Rivers\uffff", "Rivers\ufffe"} {
		t.Run(title, func(t *testing.T) {
			t.Chdir(t.TempDir())
			runSiteInit(t, title+"\n\n\n\n\n", 0, "site")
			f, err := blog.Load([]byte(siteFile(t, "site/baumkuchen.yml")))
			if err != nil || f.Title != title {
				t.Fatalf("%q: %+v %v", title, f, err)
			}
		})
	}
}

func TestSiteInitDescriptionAndAuthor(t *testing.T) {
	t.Chdir(t.TempDir())
	const special = "\x7f\u009b\ufffe\uffff"
	const description, author = "Rivers" + special, "Ada" + special
	runSiteInit(t, "\n"+description+"\n"+author+"\n\n\n", 0, "site")
	file, err := blog.Load([]byte(siteFile(t, "site/baumkuchen.yml")))
	if err != nil || file.Description != description || file.Author != author {
		t.Fatalf("settings: %+v, %v", file, err)
	}
}

func TestSiteInitRetries(t *testing.T) {
	t.Chdir(t.TempDir())
	_, prompts := runSiteInit(t, "\n\n\nbad_tag\nfr\nftp://a\nhttps:///blog\nhttps://a/blog?\nhttps://a/blog#x\nhttps://ada.github.io/\n", 0)
	if strings.Count(prompts, "Language [en]") != 2 || !strings.Contains(prompts, "not a language tag") ||
		strings.Count(prompts, "Public address") != 5 || strings.Count(prompts, "http or https origin") != 4 {
		t.Errorf("retries: %q", prompts)
	}
	file, err := blog.Load([]byte(siteFile(t, settingsName)))
	if err != nil || file.Lang != "fr" || file.URL != "https://ada.github.io" || file.Base != "" {
		t.Fatalf("settings: %+v, %v", file, err)
	}
}

func TestSiteInitEarlyEnd(t *testing.T) {
	t.Chdir(t.TempDir())
	for _, input := range []string{"", "Title\nDescription\nAuthor\n"} {
		out, prompts := runSiteInit(t, input, 1, "site")
		if _, err := os.Stat("site"); !os.IsNotExist(err) || out != "" || !strings.Contains(prompts, "input ended") {
			t.Fatalf("early end: %v, %q, %q", err, out, prompts)
		}
	}
}

func TestSiteInitForce(t *testing.T) {
	t.Chdir(t.TempDir())
	runSiteInit(t, "", 0, "--yes")
	before := siteFile(t, settingsName)
	write(t, "posts/hello.md", "mine")
	out, prompts := runSiteInit(t, "unread", 1)
	if out != "" || strings.Contains(prompts, "Site title") || !strings.Contains(prompts, "--force") || siteFile(t, settingsName) != before {
		t.Fatalf("existing settings: %q, %q", out, prompts)
	}
	out, _ = runSiteInit(t, "Changed\n\n\n\n\n", 0, "--force")
	if !strings.HasPrefix(out, settingsName+"\n\n") || siteFile(t, "posts/hello.md") != "mine" || !strings.Contains(siteFile(t, settingsName), `title: "Changed"`) {
		t.Errorf("force: %q", out)
	}
}

func TestSiteInitBuildAndCheck(t *testing.T) {
	for _, args := range [][]string{{"my_blog", "--yes"}, {"my_blog"}} {
		t.Chdir(t.TempDir())
		runSiteInit(t, "Rivers\nA river blog\nAda\nen\nhttps://ada.github.io/my-blog\n", 0, args...)
		for _, argv := range [][]string{{"build", "my_blog"}, {"check", "my_blog", "--strict"}} {
			var log strings.Builder
			if code := runWith(argv, strings.NewReader(""), &log, &log); code != 0 {
				t.Fatalf("%v returned %d: %s", argv, code, log.String())
			}
		}
	}
}

func TestSiteInitDoctor(t *testing.T) {
	for _, dir := range []string{".", "site"} {
		withDoctor := nextCommands(dir, isCommand)
		want := "baumkuchen doctor"
		if dir != "." {
			want += " " + dir
		}
		if !strings.HasSuffix(withDoctor, want+"\n") || strings.Contains(nextCommands(dir, func(string) bool { return false }), "doctor") {
			t.Errorf("unexpected next commands for %q: %q", dir, withDoctor)
		}
	}
}

func TestSiteInitForceKeepsLinkedPost(t *testing.T) {
	t.Chdir(t.TempDir())
	write(t, "posts/hello.md", "mine")
	if err := os.Link("posts/hello.md", settingsName); err != nil {
		t.Skipf("cannot make a hard link: %v", err)
	}
	runSiteInit(t, "", 0, "--yes", "--force")
	if siteFile(t, "posts/hello.md") != "mine" || siteFile(t, settingsName) == "mine" {
		t.Fatal("force should replace only the settings file")
	}
}

func TestSiteInitQuotedCommands(t *testing.T) {
	t.Chdir(t.TempDir())
	out, _ := runSiteInit(t, "unread", 0, "my blog", "--yes")
	if !strings.HasSuffix(filepath.ToSlash(out), "baumkuchen serve 'my blog' --open\nbaumkuchen new 'my blog/posts/my-first-post.md'\nbaumkuchen doctor 'my blog'\n") {
		t.Errorf("commands for a folder with spaces: %q", out)
	}
	got := nextCommands("Ada's $blog", func(string) bool { return true })
	want := `baumkuchen serve 'Ada'\''s $blog' --open
baumkuchen new 'Ada'\''s $blog/posts/my-first-post.md'
baumkuchen doctor 'Ada'\''s $blog'
`
	if filepath.ToSlash(got) != want {
		t.Errorf("commands with shell characters: %q", got)
	}
}

func TestSiteInitAddressPath(t *testing.T) {
	t.Chdir(t.TempDir())
	const origin = "https://a.github.io"
	_, prompts := runSiteInit(t, "\n\n\n\n"+origin+"/my blog\n"+origin+"/bad%\n"+origin+"/my-blog/\n", 0)
	if strings.Count(prompts, "Public address") != 3 || strings.Count(prompts, "invalid path") != 2 {
		t.Errorf("retries: %q", prompts)
	}
	file, err := blog.Load([]byte(siteFile(t, settingsName)))
	if err != nil || file.URL != origin || file.Base != "/my-blog" {
		t.Fatalf("settings: %+v, %v", file, err)
	}
}

func TestSiteInitYesControlFolder(t *testing.T) {
	t.Chdir(t.TempDir())
	for _, ch := range []string{"\x7f", "\ufffe", "\uffff"} {
		dir := "my" + ch + "blog"
		runSiteInit(t, "", 0, "--yes", dir)
		file, err := blog.Load([]byte(siteFile(t, filepath.Join(dir, settingsName))))
		if err != nil || file.Title != "My"+ch+"blog" {
			t.Fatalf("settings: %+v, %v", file, err)
		}
	}
}

func TestSiteInitInvalidSettings(t *testing.T) {
	t.Chdir(t.TempDir())
	var out strings.Builder
	cmd := &commandLine{folder: "site", values: map[string]string{"yes": "true"}}
	w := &work{cmd: cmd, out: &out}
	// A broken template must fail even when every answer is safe to quote.
	tryInit := func() {
		t.Helper()
		err := w.initFrom(starterSettings + "\nheading: [\n")
		if err == nil || !strings.Contains(err.Error(), "do not make valid settings") || out.Len() != 0 {
			t.Fatalf("invalid settings: %v, output %q", err, out.String())
		}
	}
	tryInit()
	if _, err := os.Stat("site"); !os.IsNotExist(err) {
		t.Fatalf("expected no site folder, got %v", err)
	}
	const old = "title: Original\n"
	write(t, "site/baumkuchen.yml", old)
	cmd.values["force"] = "true"
	tryInit()
	if got := siteFile(t, "site/baumkuchen.yml"); got != old {
		t.Fatalf("replaced settings with %q", got)
	}
}
