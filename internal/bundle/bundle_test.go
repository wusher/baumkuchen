package bundle

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// write puts one file in a folder and gives back its path.
func write(t *testing.T, dir, name, body string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// A program with the content inside it gives the content back, and the
// program itself still runs.
func TestWriteAndOpen(t *testing.T) {
	// arrange
	dir := t.TempDir()
	program := write(t, dir, "baumkuchen", "the program itself\n")
	content := t.TempDir()
	write(t, content, "one.md", "# One\n")
	write(t, content, filepath.Join("images", "pic.jpg"), "not a picture")
	out := filepath.Join(dir, "baumkuchen-bundle")

	// act
	n, err := Write(program, out, content)
	if err != nil {
		t.Fatal(err)
	}
	files, ok, err := Open(out)

	// assert
	if err != nil {
		t.Fatal(err)
	}
	if !ok {
		t.Fatal("the bundle says it holds nothing")
	}
	if n != 2 {
		t.Errorf("%d file(s) went in, want 2", n)
	}
	data, err := fs.ReadFile(files, Root+"/one.md")
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "# One\n" {
		t.Errorf("the file came back as %q", data)
	}
	picture, err := fs.ReadFile(files, Root+"/images/pic.jpg")
	if err != nil {
		t.Fatal(err)
	}
	if string(picture) != "not a picture" {
		t.Errorf("the picture came back as %q", picture)
	}
	// the program is still at the front of the file, so it still runs
	whole, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(whole), "the program itself\n") {
		t.Error("the program is not at the front of the bundle")
	}
}

// The same program and the same content give the same file twice.
func TestWriteIsTheSameEveryTime(t *testing.T) {
	// arrange
	dir := t.TempDir()
	program := write(t, dir, "baumkuchen", "the program itself\n")
	content := t.TempDir()
	write(t, content, "one.md", "# One\n")

	// act
	first := filepath.Join(dir, "first")
	second := filepath.Join(dir, "second")
	if _, err := Write(program, first, content); err != nil {
		t.Fatal(err)
	}
	if _, err := Write(program, second, content); err != nil {
		t.Fatal(err)
	}

	// assert
	a, err := os.ReadFile(first)
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(second)
	if err != nil {
		t.Fatal(err)
	}
	if string(a) != string(b) {
		t.Error("two builds of the same thing are not the same file")
	}
}

// A bundle written over the program itself is the program with the writing
// in it, and not the program with the writing in it twice: the old content is
// taken away before the new one goes in.
func TestWriteOverTheProgramItself(t *testing.T) {
	// arrange
	dir := t.TempDir()
	program := write(t, dir, "baumkuchen", "the program itself\n")
	content := t.TempDir()
	write(t, content, "one.md", "# One\n")

	// act
	if _, err := Write(program, program, content); err != nil {
		t.Fatal(err)
	}
	first, err := os.Stat(program)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Write(program, program, content); err != nil {
		t.Fatal(err)
	}
	second, err := os.Stat(program)
	if err != nil {
		t.Fatal(err)
	}

	// assert
	if second.Size() != first.Size() {
		t.Errorf("the bundle written over itself is %d bytes, want %d: the old content is still in it",
			second.Size(), first.Size())
	}
	files, ok, err := Open(program)
	if err != nil {
		t.Fatal(err)
	}
	if !ok {
		t.Fatal("the program says it holds nothing")
	}
	data, err := fs.ReadFile(files, Root+"/one.md")
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "# One\n" {
		t.Errorf("the file came back as %q", data)
	}
}

// A bundle of a bundle carries one set of content, not two: the old one is
// taken away before the new one goes in.
func TestWriteStripsTheOldBundle(t *testing.T) {
	// arrange
	dir := t.TempDir()
	program := write(t, dir, "baumkuchen", "the program itself\n")
	content := t.TempDir()
	write(t, content, "one.md", "# One\n")
	first := filepath.Join(dir, "first")
	if _, err := Write(program, first, content); err != nil {
		t.Fatal(err)
	}

	// act
	second := filepath.Join(dir, "second")
	if _, err := Write(first, second, content); err != nil {
		t.Fatal(err)
	}

	// assert
	firstInfo, err := os.Stat(first)
	if err != nil {
		t.Fatal(err)
	}
	secondInfo, err := os.Stat(second)
	if err != nil {
		t.Fatal(err)
	}
	if secondInfo.Size() != firstInfo.Size() {
		t.Errorf("the bundle of a bundle is %d bytes, want %d: the old bundle is still in it",
			secondInfo.Size(), firstInfo.Size())
	}
	files, ok, err := Open(second)
	if err != nil {
		t.Fatal(err)
	}
	if !ok {
		t.Fatal("the bundle says it holds nothing")
	}
	data, err := fs.ReadFile(files, Root+"/one.md")
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "# One\n" {
		t.Errorf("the file came back as %q", data)
	}
}

// The settings file is carried inside the bundle, and the one that was in the
// content folder is not carried twice.
func TestWriteWithTheSettings(t *testing.T) {
	// arrange
	dir := t.TempDir()
	program := write(t, dir, "baumkuchen", "the program itself\n")
	content := t.TempDir()
	write(t, content, "one.md", "# One\n")
	write(t, content, "baumkuchen.yml", "title: The Old One\n")
	out := filepath.Join(dir, "with-settings")

	// act
	n, err := WriteWith(program, out, content, map[string][]byte{
		Root + "/baumkuchen.yml": []byte("title: The New One\n"),
	})
	if err != nil {
		t.Fatal(err)
	}
	files, ok, err := Open(out)
	if err != nil {
		t.Fatal(err)
	}
	if !ok {
		t.Fatal("the bundle says it holds nothing")
	}

	// assert
	if n != 2 {
		t.Errorf("%d file(s) went in, want 2", n)
	}
	data, err := fs.ReadFile(files, Root+"/baumkuchen.yml")
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "title: The New One\n" {
		t.Errorf("the settings came back as %q", data)
	}
	names, err := fs.Glob(files, Root+"/baumkuchen.yml")
	if err != nil {
		t.Fatal(err)
	}
	if len(names) != 1 {
		t.Errorf("the settings are in the bundle %d times, want once", len(names))
	}
}

// A program with no content inside it says so, and that is not a fault.
func TestOpenOnAPlainProgram(t *testing.T) {
	// arrange
	dir := t.TempDir()
	program := write(t, dir, "baumkuchen", "the program itself\n")

	// act
	files, ok, err := Open(program)

	// assert
	if err != nil {
		t.Fatal(err)
	}
	if ok {
		t.Error("a plain program must not say it holds content")
	}
	if files != nil {
		t.Error("a plain program must not give any files")
	}
}

// A file that is not there is reported, not guessed at.
func TestOpenOnAMissingFile(t *testing.T) {
	// act
	_, _, err := Open(filepath.Join(t.TempDir(), "no-such-program"))

	// assert
	if err == nil {
		t.Error("opening a program that is not there must give an error")
	}
}

// A file whose mark does not match it is reported, not read as content.
func TestOpenOnAMarkedFileThatDoesNotMatch(t *testing.T) {
	// arrange
	dir := t.TempDir()
	program := write(t, dir, "baumkuchen", "the program itself\n")
	whole, err := os.ReadFile(program)
	if err != nil {
		t.Fatal(err)
	}
	broken := filepath.Join(dir, "broken")
	if err := os.WriteFile(broken, append(whole, trailer(10, len(whole)+trailerSize)...), 0o755); err != nil {
		t.Fatal(err)
	}

	// act
	_, _, err = Open(broken)

	// assert
	if err == nil {
		t.Error("a mark that does not match the file must give an error")
	}
}

// A link to a file is carried as the file it points at, so the bundle holds
// every post the folder lists.
func TestTheBundleCarriesALinkedFile(t *testing.T) {
	dir := t.TempDir()
	program := write(t, dir, "baumkuchen", "program\n")
	outside := t.TempDir()
	target := write(t, outside, "linked.md", "# Linked\n")
	content := t.TempDir()
	write(t, content, "one.md", "# One\n")
	if err := os.Symlink(target, filepath.Join(content, "two.md")); err != nil {
		t.Skip("links are not available:", err)
	}
	out := filepath.Join(dir, "b")

	n, err := Write(program, out, content)
	if err != nil {
		t.Fatal(err)
	}
	files, _, err := Open(out)
	if err != nil {
		t.Fatal(err)
	}
	data, err := fs.ReadFile(files, Root+"/two.md")
	if err != nil || string(data) != "# Linked\n" {
		t.Errorf("the linked file came back as %q, %v", data, err)
	}
	if n != 2 {
		t.Errorf("%d file(s) went in, want 2", n)
	}
}

// A folder that is only links, and is itself a link, still bundles.
func TestTheBundleCarriesAFolderOfLinks(t *testing.T) {
	dir := t.TempDir()
	program := write(t, dir, "baumkuchen", "program\n")
	outside := t.TempDir()
	target := write(t, outside, "a.md", "# A\n")
	real := t.TempDir()
	if err := os.Symlink(target, filepath.Join(real, "a.md")); err != nil {
		t.Skip("links are not available:", err)
	}
	folderLink := filepath.Join(dir, "posts")
	if err := os.Symlink(real, folderLink); err != nil {
		t.Fatal(err)
	}
	n, err := Write(program, filepath.Join(dir, "b"), folderLink)
	if err != nil || n != 1 {
		t.Fatalf("n=%d err=%v, want 1 file", n, err)
	}
}

// A link that cannot be carried fails the bundle and is named, rather than
// being left out of one that says it worked.
func TestTheBundleNamesALinkItCannotCarry(t *testing.T) {
	cases := map[string]func(t *testing.T, content string){
		"dangling": func(t *testing.T, content string) {
			_ = os.Symlink(filepath.Join(content, "nowhere.md"), filepath.Join(content, "gone.md"))
		},
		"folder": func(t *testing.T, content string) {
			_ = os.Symlink(t.TempDir(), filepath.Join(content, "gone.md"))
		},
		"unreadable loop": func(t *testing.T, content string) {
			_ = os.Symlink("gone.md", filepath.Join(content, "gone.md"))
		},
	}
	for name, mk := range cases {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			program := write(t, dir, "baumkuchen", "program\n")
			content := t.TempDir()
			write(t, content, "one.md", "# One\n")
			mk(t, content)
			_, err := Write(program, filepath.Join(dir, "b"), content)
			if err == nil || !strings.Contains(err.Error(), "gone.md") {
				t.Errorf("error %v should name gone.md", err)
			}
		})
	}
}

// A bundle written inside the folder it reads must not carry the bundle
// before it: two runs over a folder, reached by a link, give the same file.
func TestWriteInsideItsOwnFolderDoesNotCarryTheLastBundle(t *testing.T) {
	// arrange
	root := t.TempDir()
	program := write(t, root, "baumkuchen", "the program itself\n")
	real := filepath.Join(root, "real")
	write(t, real, "one.md", "# One\n")
	write(t, real, filepath.Join("posts", "two.md"), "# Two\n")
	link := filepath.Join(root, "site")
	if err := os.Symlink(real, link); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(link, "posts", "bin")
	byRealPath := filepath.Join(real, "posts", "bin")

	// act
	n1, err := Write(program, out, link)
	if err != nil {
		t.Fatal(err)
	}
	first, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	n2, err := Write(program, out, link)
	if err != nil {
		t.Fatal(err)
	}
	second, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	// a third run that names the same file by its real path
	n3, err := Write(program, byRealPath, link)
	if err != nil {
		t.Fatal(err)
	}
	third, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}

	// assert
	if n1 != 2 || n2 != 2 || n3 != 2 {
		t.Errorf("%d, %d and %d file(s) went in, want 2 each time", n1, n2, n3)
	}
	if string(first) != string(second) || string(first) != string(third) {
		t.Errorf("the bundle changed between runs: %d, %d and %d bytes", len(first), len(second), len(third))
	}
	files, ok, err := Open(out)
	if err != nil || !ok {
		t.Fatalf("open: ok=%v err=%v", ok, err)
	}
	if _, err := fs.Stat(files, Root+"/posts/bin"); err == nil {
		t.Error("the last bundle is inside the next one")
	}
}

// Write copies the program at exe to out, with the content in dir inside it.
// Only the tests use it; the program calls WriteWith.
func Write(exe, out, dir string) (int, error) {
	return WriteWith(exe, out, dir, nil)
}
