package main

import (
	"bytes"
	"fmt"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/wusher/baumkuchen/internal/blog"
)

func runGuide(t *testing.T, args ...string) string {
	t.Helper()
	var out, stderr bytes.Buffer
	if code := run(append([]string{"llm"}, args...), &out, &stderr); code != 0 || stderr.Len() != 0 {
		t.Fatalf("llm %v gave code %d, stderr %q", args, code, stderr.String())
	}
	guide := out.String()
	if !strings.HasPrefix(guide, "# ") || strings.Contains(guide, "\x1b") {
		t.Fatalf("expected plain Markdown, got %q", guide)
	}
	return guide
}

func TestLLMWithoutSettings(t *testing.T) {
	t.Chdir(t.TempDir())
	want := runGuide(t)
	if err := os.WriteFile("baumkuchen.yml", []byte("title: ["), 0600); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{nil, {"--config", "missing.yml"}, {"-q"}} {
		if runGuide(t, args...) != want {
			t.Errorf("llm %v changed the guide", args)
		}
	}
}

func TestLLMUsage(t *testing.T) {
	for _, arg := range []string{"folder", "", "--force"} {
		var out, stderr bytes.Buffer
		if code := run([]string{"llm", arg}, &out, &stderr); code != 2 {
			t.Errorf("llm %q gave code %d, want 2", arg, code)
		}
	}
}

func TestLLMGuide(t *testing.T) {
	t.Chdir(t.TempDir())
	guide := runGuide(t)
	lines := strings.Split(strings.TrimSuffix(guide, "\n"), "\n")
	if len(lines) >= 150 {
		t.Errorf("guide has %d lines, want fewer than 150", len(lines))
	}
	for _, line := range lines {
		if (strings.Contains(line, "baumkuchen init") || strings.Contains(line, "baumkuchen new")) && !strings.Contains(line, "--yes") {
			t.Errorf("command could ask questions: %s", line)
		}
	}
	if strings.Contains(guideText, "doctor") {
		t.Error("llm.md mentions doctor")
	}
	require := func(s string) {
		t.Helper()
		if !strings.Contains(guide, s) {
			t.Errorf("guide lacks %q", s)
		}
	}
	require(versionLine())
	for _, heading := range blog.DepthHeadings() {
		require("\n# " + heading + "\n")
	}
	require(strings.Join(blog.ColorNames(), ", "))
	defaults := reflect.ValueOf(blog.Defaults())
	for i := range defaults.NumField() {
		key := defaults.Type().Field(i).Tag.Get("yaml")
		value := fmt.Sprint(defaults.Field(i).Interface())
		if value == "" {
			value = `""`
		}
		prefix := "| `" + key + "` | `" + value + "` | "
		require(prefix)
		if strings.Contains(guide, prefix+" |") {
			t.Errorf("missing permitted values for %s", key)
		}
	}

	_, commands, ok := strings.Cut(guide, "## Commands\n")
	if !ok {
		t.Fatal("missing command reference")
	}
	checkFlags := func(name, block string, flags []flagDef) {
		t.Helper()
		for _, flag := range flags {
			want := "--" + flag.name
			if flag.short != "" {
				want = "-" + flag.short + ", " + want
			}
			if flag.arg {
				want += " " + flag.word
			}
			if !strings.Contains(block, want+" ") {
				t.Errorf("%s lacks %q", name, want)
			}
		}
	}
	for _, c := range commandList() {
		_, rest, found := strings.Cut(commands, "\nbaumkuchen "+c.name)
		if !found {
			t.Errorf("missing command %s", c.name)
			continue
		}
		block, _, _ := strings.Cut(rest, "\n\n")
		checkFlags(c.name, block, c.flags)
	}
	_, global, _ := strings.Cut(commands, "Global flags\n")
	checkFlags("global flags", global, globalFlags)
}
