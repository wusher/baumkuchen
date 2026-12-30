package blog

import (
	"github.com/wusher/baumkuchen/internal/content"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The settings file is read on top of the defaults, so a short file is enough.
func TestLoadFile(t *testing.T) {
	// arrange
	dir := t.TempDir()
	path := filepath.Join(dir, "settings.yml")
	body := "# a comment\ntitle: My Blog\nheading: Read deeper\nfavicon: custom.png\nbase: /somewhere\n"
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}

	// act
	cfg, found, err := LoadFile(path)

	// assert
	if err != nil {
		t.Fatal(err)
	}
	if !found {
		t.Error("the file is there, so it must be reported as found")
	}
	if cfg.Title != "My Blog" || cfg.Base != "/somewhere" {
		t.Errorf("read %+v, want the title and the base from the file", cfg)
	}
	if cfg.Heading != "Read deeper" || cfg.Favicon != "custom.png" {
		t.Errorf("read %+v, want the heading and favicon from the file", cfg)
	}
	if cfg.Posts != Defaults().Posts || cfg.Dist != Defaults().Dist || cfg.Addr != Defaults().Addr {
		t.Errorf("read %+v, want the defaults for what the file leaves out", cfg)
	}
}

// A file that is not there is not a fault: the defaults stand, and the caller
// is told so it can say something.
func TestLoadFileWhenThereIsNone(t *testing.T) {
	// arrange
	path := filepath.Join(t.TempDir(), "no-such.yml")

	// act
	cfg, found, err := LoadFile(path)

	// assert
	if err != nil {
		t.Fatalf("a missing settings file must not be an error: %v", err)
	}
	if found {
		t.Error("nothing was there, so found must be false")
	}
	if cfg != Defaults() {
		t.Errorf("read %+v, want the defaults", cfg)
	}
}

// A key that is not a setting is a typo, and a typo that is swallowed is a
// setting that quietly does nothing.
func TestLoadFileRefusesAnUnknownKey(t *testing.T) {
	// arrange
	dir := t.TempDir()
	path := filepath.Join(dir, "settings.yml")
	if err := os.WriteFile(path, []byte("title: X\nbse: /oops\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	// act
	cfg, found, err := LoadFile(path)

	// assert
	if err == nil {
		t.Fatal("an unknown key must give an error")
	}
	if !strings.Contains(err.Error(), "bse") {
		t.Errorf("the error does not name the key: %v", err)
	}
	if !found {
		t.Error("the file was there, whatever was wrong with it")
	}
	if cfg != Defaults() {
		t.Error("a bad file leaves the defaults, not half of itself")
	}
}

// The site takes its name from the settings, and every page shows it.
func TestTitleReachesThePages(t *testing.T) {
	// arrange
	dir := t.TempDir()
	postFile(t, dir, "one.md", "---\ndate: 2026-01-01\n---\n", "One")
	root := os.DirFS("../..")
	site, err := New(Config{Content: content.NewDir(dir), Templates: root, Static: root, Title: "My Blog", Heading: "Read & explore"})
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
	if !strings.Contains(index, "<title>My Blog</title>") {
		t.Error("the index tab must hold the site name once, not twice")
	}
	if !strings.Contains(post, "<title>One · My Blog</title>") {
		t.Error("a post tab must hold its own name and the site's")
	}
	if !strings.Contains(index, ">My Blog</a>") {
		t.Error("the wordmark must hold the site name")
	}
	if !strings.Contains(index, "<h1>Read &amp; explore</h1>") {
		t.Error("the homepage must show the configured heading as text")
	}
	if !strings.Contains(post, "<h1>One</h1>") {
		t.Error("a post heading must still show the post title")
	}
	if strings.Contains(index, "Four Depths") {
		t.Error("the old name is still written into the page")
	}
}

// A file with only comments, blank lines or whitespace says nothing, so the
// defaults stand, the same as an empty file.
func TestLoadTreatsAFileWithNoSettingsAsDefaults(t *testing.T) {
	cases := map[string]string{
		"empty":               "",
		"whitespace":          "  \n\t\n",
		"one comment":         "# nothing to say\n",
		"several comments":    "# one\n# two\n\n# three\n",
		"comments and blanks": "\n\n# one\n\n   \n# two\n\n",
		"comment no newline":  "# one",
		"document marker":     "---\n# only a comment\n",
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			// act
			cfg, err := Load([]byte(body))

			// assert
			if err != nil {
				t.Fatalf("a file with no settings must not be an error: %v", err)
			}
			if cfg != Defaults() {
				t.Errorf("read %+v, want the defaults", cfg)
			}
		})
	}
}

// A comments-only file is still a file that is there: LoadFile reports it
// found, with the defaults.
func TestLoadFileWithOnlyComments(t *testing.T) {
	// arrange
	path := filepath.Join(t.TempDir(), "comments.yml")
	if err := os.WriteFile(path, []byte("# one\n\n# two\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	// act
	cfg, found, err := LoadFile(path)

	// assert
	if err != nil {
		t.Fatal(err)
	}
	if !found {
		t.Error("the file is there, so it must be reported as found")
	}
	if cfg != Defaults() {
		t.Errorf("read %+v, want the defaults", cfg)
	}
}

// Malformed YAML is still an error, with or without comments around it.
func TestLoadStillRefusesMalformedYAML(t *testing.T) {
	for name, body := range map[string]string{
		"bad indent":      "# note\ntitle: [unclosed\n",
		"not a mapping":   "# note\n- a\n- b\n",
		"unknown key":     "# note\nbse: /oops\n",
		"unknown only":    "bse: /oops\n",
		"tab indentation": "title:\n\t- x\n",
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := Load([]byte(body)); err == nil {
				t.Fatal("this must give an error")
			}
		})
	}
}

func TestLinksSetting(t *testing.T) {
	if Defaults().Links != "bare" {
		t.Error("default is not bare")
	}
	f, err := Load([]byte("links: slash\n"))
	if err != nil || f.Links != "slash" {
		t.Fatalf("load: %v %q", err, f.Links)
	}
	f.Set("links", "bare")
	if f.Links != "bare" {
		t.Error("Set did not work")
	}
	err = ValidLinks("slashes")
	if err == nil || !strings.Contains(err.Error(), `"slashes"`) || !strings.Contains(err.Error(), "links") {
		t.Errorf("error: %v", err)
	}
	if ValidLinks("") != nil || ValidLinks("slash") != nil {
		t.Error("valid value refused")
	}
}

func TestValidRobots(t *testing.T) {
	if Defaults().Robots != "allow" {
		t.Error("crawlers should be allowed by default")
	}
	file, err := Load([]byte("robots: block\n"))
	if err != nil || file.Robots != "block" {
		t.Fatalf("load: %v %q", err, file.Robots)
	}
	file.Set("robots", "allow")
	if file.Robots != "allow" {
		t.Error("the flag did not override the file")
	}
	for _, rule := range []string{"allow", "block"} {
		if err := ValidRobots(rule); err != nil {
			t.Error(err)
		}
	}
	for _, rule := range []string{"", "BLOCK", "none"} {
		if err := ValidRobots(rule); err == nil || !strings.Contains(err.Error(), "robots") {
			t.Errorf("robots %q gave %v", rule, err)
		}
	}
	if _, err := New(Config{Robots: "none"}); err == nil || !strings.Contains(err.Error(), "robots") {
		t.Errorf("invalid robots setting gave %v", err)
	}
}

func TestURLSetting(t *testing.T) {
	for _, value := range []string{"", "http://localhost:8080", "https://x.org", "https://x.org/"} {
		if err := ValidURL(value); err != nil {
			t.Errorf("url %q: %v", value, err)
		}
	}
	for _, value := range []string{"x.org", "ftp://x.org", "https://", "https://user@x.org", "https://x.org/blog", "https://x.org?q", "https://x.org#short"} {
		if err := ValidURL(value); err == nil || !strings.Contains(err.Error(), "base") {
			t.Errorf("url %q: got %v, want an error explaining base", value, err)
		}
	}
}

func TestLanguageAndAuthorSettings(t *testing.T) {
	file := Defaults()
	if file.Lang != "en" || file.Author != "" {
		t.Fatalf("default language and author are %q and %q", file.Lang, file.Author)
	}
	file.Set("lang", "es-419")
	file.Set("author", "Ada Lee")
	got, err := Load([]byte("lang: es-419\nauthor: Ada Lee\n"))
	if err != nil || got != file || got.Lang != "es-419" || got.Author != "Ada Lee" {
		t.Fatalf("Load gave %+v, %v. Set gave %+v", got, err, file)
	}
	for _, lang := range []string{"", "de_CH", "en US", "de--CH", "é", "en\""} {
		if _, err := Load([]byte("lang: '" + lang + "'\n")); err == nil || !strings.Contains(err.Error(), "lang") {
			t.Errorf("lang %q gave %v, want an error naming lang", lang, err)
		}
	}
	if _, err := New(Config{Lang: "en_US"}); err == nil || !strings.Contains(err.Error(), "lang") {
		t.Errorf("New gave %v, want an error naming lang", err)
	}
}

func TestValidAITraining(t *testing.T) {
	if Defaults().AITraining != "" {
		t.Error("the default should state no preference")
	}
	for _, value := range []string{"", "allow", "block"} {
		if err := ValidAITraining(value); err != nil {
			t.Error(err)
		}
	}
	file, err := Load([]byte("ai_training: block\n"))
	if err != nil || file.AITraining != "block" {
		t.Fatalf("load: %v %q", err, file.AITraining)
	}
	const want = `ai_training: "maybe" is not one of allow, block`
	_, loadErr := Load([]byte("ai_training: maybe\n"))
	_, newErr := New(Config{AITraining: "maybe"})
	for name, err := range map[string]error{
		"ValidAITraining": ValidAITraining("maybe"),
		"Load":            loadErr,
		"New":             newErr,
	} {
		if err == nil || err.Error() != want {
			t.Errorf("%s gave %v, want %s", name, err, want)
		}
	}
}
