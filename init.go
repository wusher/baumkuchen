package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode"

	"github.com/wusher/baumkuchen/internal/blog"
)

func (w *work) init() error {
	return w.initFrom(starterSettings)
}

func (w *work) initFrom(template string) error {
	dir := w.cmd.folder
	if dir == "" {
		dir = "."
	}
	path := filepath.Join(dir, settingsName)
	force := w.cmd.bool("force")
	existing, err := os.Lstat(path)
	if err == nil && !force {
		return fmt.Errorf("%s is already there: give --force to write over it", path)
	}
	if err != nil && !os.IsNotExist(err) {
		return err
	}

	abs, err := filepath.Abs(dir)
	if err != nil {
		return err
	}
	settings, err := w.siteSettings(template, titleFromName(filepath.Base(abs)))
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	if existing != nil {
		err = replaceSettings(path, settings, existing)
	} else {
		err = writeNewFile(path, settings)
	}
	if err != nil {
		return err
	}
	fmt.Fprintln(w.out, path)

	posts := filepath.Join(dir, "posts")
	for _, folder := range []string{posts, filepath.Join(posts, "images")} {
		if err := os.Mkdir(folder, 0o755); err == nil {
			fmt.Fprintln(w.out, folder+string(filepath.Separator))
		} else if !os.IsExist(err) || !folderExists(folder) {
			return err
		}
	}
	sample := filepath.Join(posts, "hello.md")
	if err := writeNewFile(sample, starterPost); err == nil {
		fmt.Fprintln(w.out, sample)
	} else if !os.IsExist(err) {
		return err
	}
	fmt.Fprintln(w.out)
	fmt.Fprint(w.out, nextCommands(dir, isCommand))
	return nil
}

// Replace the name instead of truncating the file. It may be a link to a post.
func replaceSettings(path, settings string, existing os.FileInfo) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".baumkuchen-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.WriteString(settings); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if existing.Mode().IsRegular() {
		if err := os.Chmod(tmp.Name(), existing.Mode().Perm()); err != nil {
			return err
		}
	}
	return os.Rename(tmp.Name(), path)
}

var plainShellPath = regexp.MustCompile(`^[a-zA-Z0-9_./-]+$`)

func shellPath(path string) string {
	if plainShellPath.MatchString(path) {
		return path
	}
	return "'" + strings.ReplaceAll(path, "'", `'\''`) + "'"
}

func nextCommands(dir string, known func(string) bool) string {
	arg := ""
	if dir != "." {
		arg = " " + shellPath(dir)
	}
	post := filepath.Join(dir, "posts", "my-first-post.md")
	lines := fmt.Sprintf("baumkuchen serve%s --open\nbaumkuchen new %s\n", arg, shellPath(post))
	if known("doctor") {
		lines += "baumkuchen doctor" + arg + "\n"
	}
	return lines
}

func (w *work) siteSettings(template, title string) (string, error) {
	values := map[string]string{"title": title, "lang": "en", "author": "", "url": "", "base": ""}
	if !w.cmd.bool("yes") {
		q := w.questions()
		answer, err := q.ask("Site title [" + title + "]: ")
		if err != nil {
			return "", err
		}
		if answer != "" {
			values["title"] = answer
		}
		description, err := q.ask("Description (optional): ")
		if err != nil {
			return "", err
		}
		if description != "" {
			values["description"] = description
		}
		values["author"], err = q.ask("Author (optional): ")
		if err != nil {
			return "", err
		}
		values["lang"], err = q.askUntil("Language [en]: ", values["lang"], blog.ValidLang)
		if err != nil {
			return "", err
		}
		_, err = q.askUntil("Public address (optional): ", "", func(address string) error {
			origin, base := splitAddress(address)
			if err := blog.ValidURL(origin); err != nil {
				return err
			}
			if !validAddressPath.MatchString(base) {
				return fmt.Errorf("invalid path in the public address: use %% followed by two hex digits to escape special characters")
			}
			values["url"], values["base"] = origin, base
			return nil
		})
		if err != nil {
			return "", err
		}
	}

	// Replace only the answered lines, keeping the comments and spacing.
	lines := strings.Split(template, "\n")
	for i, line := range lines {
		key, _, _ := strings.Cut(line, ":")
		if value, ok := values[key]; ok {
			lines[i] = key + ": " + yamlQuote(value)
		}
	}
	settings := strings.Join(lines, "\n")
	// Never write a file that does not read.
	if _, err := blog.Load([]byte(settings)); err != nil {
		return "", fmt.Errorf("the answers do not make valid settings: %w", err)
	}
	return settings, nil
}

// JSON leaves DEL, C1 controls, U+FFFE and U+FFFF raw. Escape them
// so YAML can read the quoted value unchanged.
func yamlQuote(value string) string {
	quoted, _ := json.Marshal(value)
	var b strings.Builder
	for _, r := range string(quoted) {
		if unicode.IsControl(r) || r == '\uFFFE' || r == '\uFFFF' {
			fmt.Fprintf(&b, `\u%04X`, r)
		} else {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// Allow unreserved characters, sub-delimiters, slashes and percent escapes.
var validAddressPath = regexp.MustCompile(`^([a-zA-Z0-9._~!$&'()*+,;=/-]|%[0-9a-fA-F]{2})*$`)

// Leave a query or fragment on the address so ValidURL rejects it.
func splitAddress(address string) (string, string) {
	scheme, rest, ok := strings.Cut(address, "://")
	if !ok || strings.ContainsAny(address, "?#") {
		return address, ""
	}
	host, path, _ := strings.Cut(rest, "/")
	base := strings.Trim(path, "/")
	if base != "" {
		base = "/" + base
	}
	return scheme + "://" + host, base
}
