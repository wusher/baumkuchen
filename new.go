package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode"

	"github.com/wusher/baumkuchen/internal/blog"
)

func (w *work) newPost() error {
	path := w.cmd.folder
	if path == "" {
		return usagef("expected a path\n%s", strings.TrimSpace(commandUsage("new")))
	}
	if folderExists(path) {
		return fmt.Errorf("%s is a folder", path)
	}
	switch filepath.Ext(path) {
	case "":
		path += ".md"
	case ".md":
	default:
		return usagef("%s: a post needs the .md extension", path)
	}
	if info, err := os.Lstat(path); err == nil {
		if info.IsDir() {
			return fmt.Errorf("%s is a folder", path)
		}
		return fmt.Errorf("%s already exists", path)
	} else if !os.IsNotExist(err) {
		return err
	}

	text, err := w.askPost(path)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	// Another writer may have made the file while we asked the questions.
	if err := writeNewFile(path, text); err != nil {
		return err
	}
	_, err = fmt.Fprintln(w.out, path)
	return err
}

func writeNewFile(path, text string) error {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	_, err = f.WriteString(text)
	closeErr := f.Close()
	if err != nil {
		return err
	}
	return closeErr
}

type asker struct {
	input *bufio.Scanner
	out   io.Writer
}

func (w *work) questions() asker {
	return asker{bufio.NewScanner(w.in), w.err}
}

func (a asker) ask(prompt string) (string, error) {
	fmt.Fprint(a.out, prompt)
	if a.input.Scan() {
		return strings.TrimSpace(a.input.Text()), nil
	}
	if err := a.input.Err(); err != nil {
		return "", err
	}
	return "", errors.New("the input ended before the last answer: no file was written")
}

func (a asker) askUntil(prompt, fallback string, check func(string) error) (string, error) {
	for {
		answer, err := a.ask(prompt)
		if err != nil {
			return "", err
		}
		if answer == "" {
			answer = fallback
		}
		if err := check(answer); err != nil {
			fmt.Fprintln(a.out, err)
			continue
		}
		return answer, nil
	}
}

func titleFromName(base string) string {
	words := strings.NewReplacer("-", " ", "_", " ").Replace(base)
	letters := []rune(strings.TrimSpace(words))
	if len(letters) > 0 {
		letters[0] = unicode.ToUpper(letters[0])
	}
	return string(letters)
}

func (w *work) askPost(path string) (string, error) {
	title, hasTitle := w.cmd.text("title")
	if strings.ContainsAny(title, "\r\n") {
		return "", usagef("--title must fit on one line")
	}
	date, hasDate := w.cmd.text("date")
	var day time.Time
	var err error
	if hasDate {
		day, err = time.Parse(time.DateOnly, date)
		if err != nil {
			return "", usagef("--date needs a date in the form YYYY-MM-DD")
		}
	}

	q := w.questions()
	ask := func(prompt string) (string, error) {
		if w.cmd.bool("yes") {
			return "", nil
		}
		return q.ask(prompt)
	}

	base := strings.TrimSuffix(filepath.Base(path), ".md")
	defaultTitle := titleFromName(base)
	if !hasTitle {
		title, err = ask("Title [" + defaultTitle + "]: ")
		if err != nil {
			return "", err
		}
	}
	if title == "" {
		title = defaultTitle
	}

	today := time.Now().Format(time.DateOnly)
	for !hasDate {
		answer, err := ask("Date [" + today + "]: ")
		if err != nil {
			return "", err
		}
		if answer == "" {
			answer = today
		}
		day, err = time.Parse(time.DateOnly, answer)
		if err == nil {
			break
		}
		fmt.Fprintln(w.err, "Write the date as YYYY-MM-DD.")
	}
	tag, hasTag := w.cmd.text("tag")
	if !hasTag {
		tag, err = ask("Tag (optional): ")
		if err != nil {
			return "", err
		}
	}
	if _, given := w.cmd.text("draft"); given {
		return blog.NewPost(title, day, tag, w.cmd.bool("draft")), nil
	}
	for {
		answer, err := ask("Draft? [Y/n]: ")
		if err != nil {
			return "", err
		}
		switch strings.ToLower(answer) {
		case "", "y", "yes":
			return blog.NewPost(title, day, tag, true), nil
		case "n", "no":
			return blog.NewPost(title, day, tag, false), nil
		}
		fmt.Fprintln(w.err, "Answer yes or no.")
	}
}
