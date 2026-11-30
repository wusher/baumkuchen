package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

// "make export" gives the folder to the program only when the caller names
// one with DIST. When the caller does not, the program reads $(CONFIG) and
// makes the folder in it relative to the file, as every other command does.
// These tests run the real target in a fixture. A stand-in for "go" copies a
// program built once, so the target does not need the source.

var (
	builtOnce sync.Once
	builtPath string
	builtErr  error
)

// program builds the program once for the whole run.
func program(t *testing.T) string {
	t.Helper()
	builtOnce.Do(func() {
		dir, err := os.MkdirTemp("", "bk-export-prog")
		if err != nil {
			builtErr = err
			return
		}
		builtPath = filepath.Join(dir, "baumkuchen")
		out, err := exec.Command("go", "build", "-o", builtPath, ".").CombinedOutput()
		if err != nil {
			builtErr = &exec.ExitError{Stderr: out}
		}
	})
	if builtErr != nil {
		t.Fatalf("the program cannot be built: %v", builtErr)
	}
	return builtPath
}

// exportFixture is a folder with the Makefile, a stand-in "go" and a site in
// sites/demo, and the PATH that finds them.
type exportFixture struct {
	root string
	path string
}

func newExportFixture(t *testing.T) *exportFixture {
	t.Helper()
	prog := program(t)
	root := t.TempDir()
	bin := t.TempDir()
	for _, need := range []string{"make", "sh", "awk", "git", "date", "tr", "sed", "mkdir", "cp", "chmod", "cat", "rm"} {
		path, err := exec.LookPath(need)
		if err != nil {
			t.Skipf("%s is not installed, so the target cannot run here", need)
		}
		if err := os.Symlink(path, filepath.Join(bin, need)); err != nil {
			t.Fatal(err)
		}
	}
	// the stand-in for go: write the program where -o says
	stub := "#!/bin/sh\nwhile [ $# -gt 0 ]; do\n" +
		"  if [ \"$1\" = -o ]; then cp '" + prog + "' \"$2\"; exit 0; fi\n" +
		"  shift\ndone\nexit 1\n"
	if err := os.WriteFile(filepath.Join(bin, "go"), []byte(stub), 0o755); err != nil {
		t.Fatal(err)
	}
	mk, err := os.ReadFile("Makefile")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "Makefile"), mk, 0o644); err != nil {
		t.Fatal(err)
	}
	return &exportFixture{root: root, path: bin}
}

// site writes a settings file and one post into a folder under the root.
func (f *exportFixture) site(t *testing.T, folder, settings string) {
	t.Helper()
	dir := filepath.Join(f.root, folder)
	if err := os.MkdirAll(filepath.Join(dir, "posts"), 0o755); err != nil {
		t.Fatal(err)
	}
	post, err := os.ReadFile(filepath.Join("test-blog", "how-to-read.md"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "posts", "how-to-read.md"), post, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "baumkuchen.yml"), []byte(settings), 0o644); err != nil {
		t.Fatal(err)
	}
}

// sentinel puts a file in a folder under the root and gives its path.
func (f *exportFixture) sentinel(t *testing.T, folder string) string {
	t.Helper()
	dir := filepath.Join(f.root, folder)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(dir, "keep.txt")
	if err := os.WriteFile(p, []byte("mine"), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

// export runs "make export" in the root with the arguments and gives the
// output and the exit status.
func (f *exportFixture) export(t *testing.T, args ...string) (string, int) {
	t.Helper()
	cmd := exec.Command("make", append([]string{"export"}, args...)...)
	cmd.Dir = f.root
	cmd.Env = []string{"PATH=" + f.path, "HOME=" + t.TempDir()}
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	status := 0
	if err := cmd.Run(); err != nil {
		exit, ok := err.(*exec.ExitError)
		if !ok {
			t.Fatalf("make cannot be started: %v", err)
		}
		status = exit.ExitCode()
	}
	return out.String(), status
}

func (f *exportFixture) has(rel string) bool {
	_, err := os.Stat(filepath.Join(f.root, rel))
	return err == nil
}

func (f *exportFixture) wantKept(t *testing.T, p string) {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil || string(b) != "mine" {
		t.Fatalf("the file %s was touched: %q, %v", p, b, err)
	}
}

const demoSettings = "posts: posts\nbase: /\n"

func TestExportWritesTheFolderTheNestedSettingsName(t *testing.T) {
	// arrange
	f := newExportFixture(t)
	f.site(t, "sites/demo", demoSettings+"dist: public\n")
	keep := f.sentinel(t, "public")

	// act
	out, status := f.export(t, "CONFIG=sites/demo/baumkuchen.yml")

	// assert
	if status != 0 {
		t.Fatalf("export failed with %d: %s", status, out)
	}
	if !f.has("sites/demo/public/index.html") {
		t.Fatalf("the site is not in the folder next to the settings: %s", out)
	}
	if f.has("public/index.html") {
		t.Fatal("the site was written into a folder of the same name where make ran")
	}
	f.wantKept(t, keep)
}

func TestExportKeepsAQuotedFolderWithASpace(t *testing.T) {
	// arrange
	f := newExportFixture(t)
	f.site(t, "sites/demo", demoSettings+"dist: \"my site\"\n")
	keep := f.sentinel(t, "my")

	// act
	out, status := f.export(t, "CONFIG=sites/demo/baumkuchen.yml")

	// assert
	if status != 0 {
		t.Fatalf("export failed with %d: %s", status, out)
	}
	if !f.has("sites/demo/my site/index.html") {
		t.Fatalf("the site is not in the folder with the space: %s", out)
	}
	f.wantKept(t, keep)
}

func TestExportGivesTheDefaultFolderWhenTheSettingsNameNone(t *testing.T) {
	// arrange
	f := newExportFixture(t)
	f.site(t, "sites/demo", demoSettings)

	// act
	out, status := f.export(t, "CONFIG=sites/demo/baumkuchen.yml")

	// assert
	if status != 0 {
		t.Fatalf("export failed with %d: %s", status, out)
	}
	if !f.has("dist/index.html") && !f.has("sites/demo/dist/index.html") {
		t.Fatalf("the site is in neither the default folder nor beside the settings: %s", out)
	}
}

func TestExportKeepsADistGivenOnTheCommandLine(t *testing.T) {
	// arrange
	f := newExportFixture(t)
	f.site(t, "sites/demo", demoSettings+"dist: public\n")

	// act
	out, status := f.export(t, "CONFIG=sites/demo/baumkuchen.yml", "DIST=out dir")

	// assert
	if status != 0 {
		t.Fatalf("export failed with %d: %s", status, out)
	}
	if !f.has("out dir/index.html") {
		t.Fatalf("the folder the caller gave was not used: %s", out)
	}
	if f.has("sites/demo/public/index.html") {
		t.Fatal("the settings folder was used over the caller's")
	}
}

func TestExportRefusesAnUnsafeDist(t *testing.T) {
	for _, dist := range []string{"/", ".", ".."} {
		// arrange
		f := newExportFixture(t)
		f.site(t, "sites/demo", demoSettings)
		keep := f.sentinel(t, "sites/demo")

		// act
		out, status := f.export(t, "CONFIG=sites/demo/baumkuchen.yml", "DIST="+dist)

		// assert
		if status == 0 || !strings.Contains(out, "refusing to clean") {
			t.Fatalf("DIST=%s was not refused (%d): %s", dist, status, out)
		}
		f.wantKept(t, keep)
	}
}

func TestExportRefusesAnUnsafeFolderInTheSettings(t *testing.T) {
	for _, dist := range []string{"/", "."} {
		// arrange
		f := newExportFixture(t)
		f.site(t, "sites/demo", demoSettings+"dist: "+dist+"\n")
		keep := f.sentinel(t, "sites/demo")

		// act
		out, status := f.export(t, "CONFIG=sites/demo/baumkuchen.yml")

		// assert
		if status == 0 || !strings.Contains(out, "refusing to clean") {
			t.Fatalf("dist: %s in the settings was not refused (%d): %s", dist, status, out)
		}
		if f.has("sites/demo/index.html") {
			t.Fatal("a site was written into the settings folder")
		}
		f.wantKept(t, keep)
	}
}
