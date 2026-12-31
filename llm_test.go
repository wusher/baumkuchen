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
	if len(lines) >= 200 {
		t.Errorf("guide has %d lines, want fewer than 200", len(lines))
	}
	for _, line := range lines {
		if (strings.Contains(line, "baumkuchen init") || strings.Contains(line, "baumkuchen new")) && !strings.Contains(line, "--yes") {
			t.Errorf("command could ask questions: %s", line)
		}
	}
	require := func(s string) {
		t.Helper()
		if !strings.Contains(guide, s) {
			t.Errorf("guide lacks %q", s)
		}
	}
	require(versionLine())
	require("order: 1")
	require("order: 2")
	foundPinnedOrder := false
	for _, paragraph := range strings.Split(guide, "\n\n") {
		if strings.Contains(paragraph, "pinned: true") && strings.Contains(paragraph, "order: 1") {
			foundPinnedOrder = true
			break
		}
	}
	if !foundPinnedOrder {
		t.Error("guide lacks an order example for pinned pages")
	}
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

func TestLLMSetup(t *testing.T) {
	t.Chdir(t.TempDir())
	guide := runGuide(t)
	var commands []string
	for _, block := range strings.Split(guide, "```sh\n")[1:] {
		example, _, _ := strings.Cut(block, "\n```")
		commands = append(commands, strings.Split(example, "\n")...)
	}
	want := []string{"init", "new", "doctor", "check", "build"}
	if len(commands) != len(want) {
		t.Fatalf("want examples for %v, got %q", want, commands)
	}
	for i, line := range commands {
		args := strings.Fields(line)
		if len(args) < 2 || args[0] != "baumkuchen" || args[1] != want[i] {
			t.Fatalf("expected baumkuchen %s, got %q", want[i], line)
		}
		var out, stderr bytes.Buffer
		if code := run(args[1:], &out, &stderr); code != 0 {
			t.Fatalf("%s gave code %d\n%s%s", line, code, out.String(), stderr.String())
		}
	}
}

func TestLLMPublishAndTroubleshoot(t *testing.T) {
	t.Chdir(t.TempDir())
	guide := runGuide(t)
	_, rest, ok := strings.Cut(guide, "\n## Publish\n")
	if !ok {
		t.Fatal("missing Publish heading")
	}
	publish, trouble, ok := strings.Cut(rest, "\n## Troubleshoot\n")
	if !ok {
		t.Fatal("missing Troubleshoot heading")
	}
	for _, s := range []string{"baumkuchen build", "base: /repo", "links: slash", "`url`"} {
		if !strings.Contains(publish, s) {
			t.Errorf("Publish lacks %q", s)
		}
	}
	trouble, _, _ = strings.Cut(trouble, "\n## ")
	_, afterDoctor, ok := strings.Cut(trouble, "doctor --json")
	if !ok || !strings.Contains(afterDoctor, "check --json") {
		t.Error("expected doctor --json followed by check --json")
	}
	for _, symptom := range []string{
		"A post does not show",
		"404 for a link on the host",
		"Broken styles on a project page",
		"No favicon",
		"No sitemap or feed",
		"The server does not start",
	} {
		_, row, found := strings.Cut(trouble, "\n| "+symptom+" |")
		row, _, _ = strings.Cut(row, "\n")
		cells := strings.Split(row, "|")
		if !found || len(cells) != 3 || strings.TrimSpace(cells[0]) == "" || strings.TrimSpace(cells[1]) == "" {
			t.Errorf("missing cause or fix for %q", symptom)
		}
	}
}
