package main

import (
	"os"
	"regexp"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

func readRepoFile(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func loadGoreleaser(t *testing.T) map[string]any {
	t.Helper()
	var cfg map[string]any
	if err := yaml.Unmarshal([]byte(readRepoFile(t, ".goreleaser.yaml")), &cfg); err != nil {
		t.Fatal(err)
	}
	return cfg
}

func firstBuild(t *testing.T, cfg map[string]any) map[string]any {
	t.Helper()
	builds, _ := cfg["builds"].([]any)
	if len(builds) != 1 {
		t.Fatalf("want one build, got %d", len(builds))
	}
	return builds[0].(map[string]any)
}

func strList(v any) []string {
	var out []string
	l, _ := v.([]any)
	for _, x := range l {
		out = append(out, x.(string))
	}
	return out
}

func TestTheReleaseConfigSetsTheNameOfTheBuild(t *testing.T) {
	flags := strings.Join(strList(firstBuild(t, loadGoreleaser(t))["ldflags"]), " ")
	re := regexp.MustCompile(`-X main\.(\w+)=`)
	got := map[string]bool{}
	for _, m := range re.FindAllStringSubmatch(flags, -1) {
		got[m[1]] = true
	}
	src := readRepoFile(t, "main.go")
	mk := readRepoFile(t, "Makefile")
	for _, name := range []string{"version", "commit", "date"} {
		if !got[name] {
			t.Errorf("ldflags do not set main.%s", name)
		}
		if !regexp.MustCompile(`(?m)^\s*` + name + `\s`).MatchString(src) {
			t.Errorf("main.go has no variable %s", name)
		}
		if !strings.Contains(mk, "-X main."+name+"=") {
			t.Errorf("Makefile does not set main.%s", name)
		}
	}
	if len(got) != 3 {
		t.Errorf("ldflags set %v, want three", got)
	}
}

func TestTheReleaseConfigBuildsForTheSameSystemsAsMakeReleases(t *testing.T) {
	b := firstBuild(t, loadGoreleaser(t))
	want := map[string][]string{
		"goos":   {"linux", "darwin", "windows"},
		"goarch": {"amd64", "arm64"},
	}
	mk := readRepoFile(t, "Makefile")
	for key, vals := range want {
		got := strings.Join(strList(b[key]), " ")
		if got != strings.Join(vals, " ") {
			t.Errorf("%s = %q, want %q", key, got, vals)
		}
		loopVar := map[string]string{"goos": "os", "goarch": "arch"}[key]
		if !strings.Contains(mk, "for "+loopVar+" in "+strings.Join(vals, " ")+";") {
			t.Errorf("Makefile releases loop does not name %v", vals)
		}
	}
	if !strings.Contains(strings.Join(strList(b["env"]), " "), "CGO_ENABLED=0") {
		t.Error("CGO_ENABLED=0 missing")
	}
	if !strings.Contains(strings.Join(strList(b["flags"]), " "), "-trimpath") {
		t.Error("-trimpath missing")
	}
}

func TestTheReleaseWorkflowRunsOnATagAndChecksFirst(t *testing.T) {
	text := readRepoFile(t, ".github/workflows/release.yml")
	var wf struct {
		On          map[string]struct{ Tags []string } `yaml:"on"`
		Permissions map[string]string
	}
	if err := yaml.Unmarshal([]byte(text), &wf); err != nil {
		t.Fatal(err)
	}
	if tags := wf.On["push"].Tags; len(tags) != 1 || tags[0] != "v*" {
		t.Errorf("tags = %v, want [v*]", tags)
	}
	if wf.Permissions["contents"] != "write" {
		t.Error("needs contents: write")
	}
	if !strings.Contains(text, "fetch-depth: 0") {
		t.Error("needs fetch-depth: 0")
	}
	pos := func(s string) int { return strings.Index(text, s) }
	g := pos("goreleaser/goreleaser-action")
	if g < 0 {
		t.Fatal("no goreleaser step")
	}
	for _, s := range []string{"run: make check", "run: make test", "run: make release", "run: scripts/smoke.sh build/baumkuchen"} {
		if p := pos(s); p < 0 || p > g {
			t.Errorf("%q must come before the goreleaser step", s)
		}
	}
}

func TestTheReleaseWritesInsideBuild(t *testing.T) {
	dist, _ := loadGoreleaser(t)["dist"].(string)
	if !strings.HasPrefix(dist, "build/") {
		t.Errorf("dist = %q, want under build/", dist)
	}
	if !strings.Contains(readRepoFile(t, ".gitignore"), "build/") {
		t.Error("build/ is not git-ignored")
	}
}
