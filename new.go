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
	if _, name := filepath.Split(path); name == "" {
		return usagef("%s: expected a file name", path)
	}
	switch filepath.Ext(path) {
	case "":
		path += ".md"
	case ".md":
	default:
		return usagef("%s: a post needs the .md extension", path)
	}
	if strings.TrimSuffix(filepath.Base(path), ".md") == "" {
		return usagef("%s: expected a file name before .md", path)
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
	tag, hasTag := w.cmd.text("tag")
	if strings.ContainsAny(tag, "\r\n") {
		return "", usagef("--tag must fit on one line")
	}
	date, hasDate := w.cmd.text("date")
	day := time.Now()
	var err error
	if hasDate {
		day, err = time.Parse(time.DateOnly, date)
		if err != nil {
			return "", usagef("--date needs a date in the form YYYY-MM-DD")
		}
	}

	_, hasDraft := w.cmd.text("draft")
	draft := !hasDraft || w.cmd.bool("draft")
	if title == "" {
		title = titleFromName(strings.TrimSuffix(filepath.Base(path), ".md"))
	}
	title = strings.TrimSpace(title)
	yes := w.cmd.bool("yes")
	if title == "" && (hasTitle || yes) {
		return "", usagef("write --title with a non-empty title")
	}
	if yes {
		return blog.NewPost(title, day, tag, draft), nil
	}

	q := w.questions()
	if !hasTitle {
		title, err = q.askUntil("Title ["+title+"]: ", title, func(answer string) error {
			if answer == "" {
				return errors.New("Write a title.")
			}
			return nil
		})
		if err != nil {
			return "", err
		}
	}
	if !hasDate {
		today := day.Format(time.DateOnly)
		_, err = q.askUntil("Date ["+today+"]: ", today, func(answer string) error {
			parsed, err := time.Parse(time.DateOnly, answer)
			if err != nil {
				return errors.New("Write the date as YYYY-MM-DD.")
			}
			day = parsed
			return nil
		})
		if err != nil {
			return "", err
		}
	}
	if !hasTag {
		tag, err = q.ask("Tag (optional): ")
		if err != nil {
			return "", err
		}
	}
	if !hasDraft {
		_, err = q.askUntil("Draft? [Y/n]: ", "y", func(answer string) error {
			switch strings.ToLower(answer) {
			case "y", "yes":
				draft = true
			case "n", "no":
				draft = false
			default:
				return errors.New("Answer yes or no.")
			}
			return nil
		})
		if err != nil {
			return "", err
		}
	}
	return blog.NewPost(title, day, tag, draft), nil
}
