package main

import (
	"bytes"
	"io"
	"os"
	"strings"
	"testing"
	"time"
)

func runNew(t *testing.T, input io.Reader, want int, args ...string) (string, string) {
	t.Helper()
	var out, prompts bytes.Buffer
	code := runWith(append([]string{"new"}, args...), input, &out, &prompts)
	if code != want || code != 0 && out.Len() != 0 {
		t.Fatalf("got code %d, want %d, stdout %q, stderr %q", code, want, out.String(), prompts.String())
	}
	return out.String(), prompts.String()
}

func checkPostFile(t *testing.T, path, want string) {
	t.Helper()
	got, err := os.ReadFile(path)
	if err != nil || string(got) != want {
		t.Fatalf("read %s: %v, got %q, want %q", path, err, got, want)
	}
}

const emptyDepths = "\n# Sentence\n\n# Paragraph\n\n# Short\n\n# Medium\n\n# Long\n"

func TestNewExample(t *testing.T) {
	t.Chdir(t.TempDir())
	const path = "posts/why-rivers-meander.md"
	out, prompts := runNew(t, strings.NewReader("\n2026-12-30\ngeography\n\n"), 0, path, "--quiet", "--config", "missing.yml")
	if out != path+"\n" || !strings.HasPrefix(prompts, "Title [Why rivers meander]: Date [") ||
		!strings.HasSuffix(prompts, "]: Tag (optional): Draft? [Y/n]: ") {
		t.Fatalf("stdout %q, stderr %q", out, prompts)
	}
	checkPostFile(t, path, "---\ndate: 2026-12-30\ntag: geography\ndraft: true\n---\n\n# Why rivers meander\n"+emptyDepths)
}

func TestNewDefaults(t *testing.T) {
	t.Chdir(t.TempDir())
	today := time.Now().Format(time.DateOnly)
	out, prompts := runNew(t, strings.NewReader("\n\n  \n\n"), 0, "why_rivers-meander")
	if out != "why_rivers-meander.md\n" || !strings.Contains(prompts, "Date ["+today+"]") {
		t.Fatalf("stdout %q, stderr %q", out, prompts)
	}
	checkPostFile(t, "why_rivers-meander.md", "---\ndate: "+today+"\ndraft: true\n---\n\n# Why rivers meander\n"+emptyDepths)
}

func TestNewAnswers(t *testing.T) {
	for _, answer := range []string{"Y", "yEs", "n", "NO"} {
		t.Run(answer, func(t *testing.T) {
			t.Chdir(t.TempDir())
			input := " Rivers \n2026-02-29\n 2024-02-29 \n water \nmaybe\n " + answer + " \n"
			_, prompts := runNew(t, strings.NewReader(input), 0, "post.md")
			if strings.Count(prompts, "Date [") != 2 || strings.Count(prompts, "Draft?") != 2 {
				t.Fatalf("expected two retries, got %q", prompts)
			}
			draft := ""
			if answer == "Y" || answer == "yEs" {
				draft = "draft: true\n"
			}
			checkPostFile(t, "post.md", "---\ndate: 2024-02-29\ntag: water\n"+draft+"---\n\n# Rivers\n"+emptyDepths)
		})
	}
}

func TestNewPaths(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.Mkdir("new", 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir("folder.md", 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile("old.md", []byte("keep"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		args    []string
		code    int
		message string
	}{
		{nil, 2, "baumkuchen new PATH"},
		{[]string{"a", "b"}, 2, "one path"},
		{[]string{"build"}, 2, "path as ./build"},
		{[]string{"bad.txt"}, 2, ".md"},
		{[]string{"old"}, 1, "old.md"},
		{[]string{"folder.md"}, 1, "folder"},
		{[]string{"./new"}, 1, "folder"},
	} {
		_, msg := runNew(t, strings.NewReader("\n\n\n\n"), tc.code, tc.args...)
		if strings.Contains(msg, "Title") || !strings.Contains(msg, tc.message) {
			t.Errorf("%v: unexpected stderr %q", tc.args, msg)
		}
	}
	if _, err := os.Stat("bad.txt"); !os.IsNotExist(err) {
		t.Fatalf("expected no bad.txt, got %v", err)
	}
	checkPostFile(t, "old.md", "keep")
	cmd, err := readArgs([]string{"check", "./new"})
	if err != nil || cmd.folder != "./new" {
		t.Fatalf("check ./new: %v, %v", cmd, err)
	}
}

func TestNewIncomplete(t *testing.T) {
	t.Chdir(t.TempDir())
	for _, input := range []io.Reader{nil, strings.NewReader("\n\n\n")} {
		runNew(t, input, 1, "post.md")
		if _, err := os.Stat("post.md"); !os.IsNotExist(err) {
			t.Fatalf("expected no post, got %v", err)
		}
	}
}

type answerReader func([]byte) (int, error)

func (read answerReader) Read(p []byte) (int, error) { return read(p) }

func TestNewFileAppears(t *testing.T) {
	t.Chdir(t.TempDir())
	last := answerReader(func(p []byte) (int, error) {
		if err := os.WriteFile("post.md", []byte("keep"), 0o644); err != nil {
			t.Fatal(err)
		}
		return copy(p, "\n"), io.EOF
	})
	runNew(t, io.MultiReader(strings.NewReader("\n\n\n"), last), 1, "post.md")
	checkPostFile(t, "post.md", "keep")
}
