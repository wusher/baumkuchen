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

func TestNewMissingFileName(t *testing.T) {
	t.Run("empty title without a default", func(t *testing.T) {
		t.Chdir(t.TempDir())
		_, msg := runNew(t, strings.NewReader("\n\n\n"), 2, "drafts/___.md", "--title", "")
		if !strings.Contains(msg, "--title") || strings.Contains(msg, "Title [") || strings.Contains(msg, "Date [") {
			t.Errorf("stderr %q", msg)
		}
		if _, err := os.Stat("drafts"); !os.IsNotExist(err) {
			t.Fatalf("expected no drafts folder, got %v", err)
		}
	})
	t.Run("blank title", func(t *testing.T) {
		t.Chdir(t.TempDir())
		runNew(t, nil, 2, "___.md", "--title", "   ", "--yes")
		if _, err := os.Stat("___.md"); !os.IsNotExist(err) {
			t.Fatalf("expected no post, got %v", err)
		}
	})
	t.Run("empty title with a default", func(t *testing.T) {
		t.Chdir(t.TempDir())
		runNew(t, nil, 0, "rivers.md", "--title", "", "--yes")
		if got, _ := os.ReadFile("rivers.md"); !strings.Contains(string(got), "\n# Rivers\n") {
			t.Errorf("post %q", got)
		}
	})
	t.Run("blank title with a default", func(t *testing.T) {
		t.Chdir(t.TempDir())
		runNew(t, nil, 0, "rivers.md", "--title", "   ", "--yes")
		if got, _ := os.ReadFile("rivers.md"); !strings.Contains(string(got), "\n# Rivers\n") {
			t.Errorf("post %q", got)
		}
	})

	t.Chdir(t.TempDir())
	out, msg := runNew(t, nil, 2, "drafts/", "--yes")
	if out != "" || !strings.Contains(msg, "file name") {
		t.Errorf("stdout %q, stderr %q", out, msg)
	}
	runNew(t, noAnswers(t), 2, "drafts/")
	for _, path := range []string{"drafts/.md", ".md"} {
		out, msg := runNew(t, noAnswers(t), 2, path, "--yes")
		if out != "" || !strings.Contains(msg, "file name") || strings.Contains(msg, "Title") {
			t.Errorf("%s: stdout %q, stderr %q", path, out, msg)
		}
	}
	if out, _ := runNew(t, nil, 2, "drafts/___.md", "--yes"); out != "" {
		t.Errorf("stdout %q", out)
	}
	if _, err := os.Stat("drafts"); !os.IsNotExist(err) {
		t.Fatalf("expected no drafts folder, got %v", err)
	}
	runNew(t, noAnswers(t), 0, "drafts/___.md", "--title", "T", "--yes")
	if _, msg := runNew(t, strings.NewReader("\nSecond\n\n\n\n"), 0, "./-.md"); !strings.Contains(msg, "Write a title") {
		t.Errorf("stderr %q", msg)
	}
	if got, _ := os.ReadFile("-.md"); !strings.Contains(string(got), "\n# Second\n") {
		t.Errorf("post %q", got)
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

func TestNewFlagAnswers(t *testing.T) {
	today := time.Now().Format(time.DateOnly)
	const title = "Title [Post]: "
	date := "Date [" + today + "]: "
	const tag = "Tag (optional): "
	const draft = "Draft? [Y/n]: "
	for _, tc := range []struct {
		name                   string
		flags                  []string
		input, prompts, fields string
	}{
		{"trimmed title", []string{"--title", "  Rivers  "}, "2024-02-29\nwater\nn\n", date + tag + draft, "tag: water\n"},
		{"title", []string{"--title", "Rivers"}, "2024-02-29\nwater\nn\n", date + tag + draft, "tag: water\n"},
		{"date", []string{"--date", "2024-02-29"}, "Rivers\nwater\nn\n", title + tag + draft, "tag: water\n"},
		{"tag", []string{"--tag", "water"}, "Rivers\n2024-02-29\nn\n", title + date + draft, "tag: water\n"},
		{"empty tag", []string{"--tag", ""}, "Rivers\n2024-02-29\nn\n", title + date + draft, ""},
		{"draft", []string{"--draft"}, "Rivers\n2024-02-29\n\n", title + date + tag, "draft: true\n"},
		{"published", []string{"--draft=false"}, "Rivers\n2024-02-29\n\n", title + date + tag, ""},
		{"mixed", []string{"--date=2024-02-29", "--tag="}, "Rivers\nn\n", title + draft, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Chdir(t.TempDir())
			_, prompts := runNew(t, strings.NewReader(tc.input), 0, append([]string{"post.md"}, tc.flags...)...)
			if prompts != tc.prompts {
				t.Fatalf("got prompts %q, want %q", prompts, tc.prompts)
			}
			checkPostFile(t, "post.md", "---\ndate: 2024-02-29\n"+tc.fields+"---\n\n# Rivers\n"+emptyDepths)
		})
	}
}

func noAnswers(t *testing.T) io.Reader {
	return answerReader(func([]byte) (int, error) {
		t.Fatal("unexpected read from stdin")
		return 0, io.EOF
	})
}

func TestNewYes(t *testing.T) {
	today := time.Now().Format(time.DateOnly)
	for _, tc := range []struct {
		name                string
		flags               []string
		date, fields, title string
	}{
		{"defaults", []string{"--yes"}, today, "draft: true\n", "Rivers"},
		{"example", []string{"--title", "Why rivers meander", "--tag", "geography", "--yes"}, today, "tag: geography\ndraft: true\n", "Why rivers meander"},
		{"short", []string{"-y"}, today, "draft: true\n", "Rivers"},
		{"all", []string{"--yes", "--title", "Water", "--date", "2026-01-01", "--tag", "rain", "--draft=false"}, "2026-01-01", "tag: rain\n", "Water"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Chdir(t.TempDir())
			const path = "posts/rivers.md"
			out, prompts := runNew(t, noAnswers(t), 0, append([]string{path}, tc.flags...)...)
			if out != path+"\n" || prompts != "" {
				t.Fatalf("stdout %q, stderr %q", out, prompts)
			}
			checkPostFile(t, path, "---\ndate: "+tc.date+"\n"+tc.fields+"---\n\n# "+tc.title+"\n"+emptyDepths)
		})
	}
}

func TestNewBadFlags(t *testing.T) {
	t.Chdir(t.TempDir())
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"post.md", "--date", "tomorrow"}, "YYYY-MM-DD"},
		{[]string{"post.md", "--date", "2026-13-01", "--yes"}, "YYYY-MM-DD"},
		{[]string{"post.md", "--title", "a\nb"}, "one line"},
		{[]string{"post.md", "--title", "a\rb"}, "one line"},
		{[]string{"post.md", "--yes", "--tag", "a\ndraft: false\nimage: x"}, "one line"},
		{[]string{"post.md", "--tag", "a\rb"}, "one line"},
		{[]string{"--drafts"}, "did you mean `--draft`?"},
	} {
		_, msg := runNew(t, noAnswers(t), 2, tc.args...)
		if !strings.Contains(msg, tc.want) || strings.Contains(msg, "Title [") || strings.Contains(msg, "Date [") {
			t.Errorf("%q: unexpected stderr %q", tc.args, msg)
		}
		if _, err := os.Stat("post.md"); !os.IsNotExist(err) {
			t.Fatalf("expected no post, got %v", err)
		}
	}
}
