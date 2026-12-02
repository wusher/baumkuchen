package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// scripts/link-posts.sh may replace a link that points nowhere. It must never
// remove a regular file that sits where ./posts should be: that file may be
// someone's work. These tests run the real script, and the real Make targets
// that call it, against fixtures in a temporary folder.

const keptBytes = "my only copy of a draft\n\x00\xff binary too\n"

type posts struct {
	dir    string // the folder the fixture lives in
	path   string // where posts is, or is meant to be
	target string // a real folder to link to
}

func newPosts(t *testing.T) posts {
	t.Helper()
	dir := t.TempDir()
	target := filepath.Join(dir, "writing")
	if err := os.Mkdir(target, 0o755); err != nil {
		t.Fatal(err)
	}
	return posts{dir: dir, path: filepath.Join(dir, "posts"), target: target}
}

func runCmd(t *testing.T, dir string, env []string, name string, args ...string) (string, int) {
	t.Helper()
	return runCmdIn(t, dir, env, "", name, args...)
}

// runCmdIn is runCmd with text on standard input, for the path the script asks for.
func runCmdIn(t *testing.T, dir string, env []string, stdin, name string, args ...string) (string, int) {
	t.Helper()
	if _, err := exec.LookPath(name); err != nil {
		t.Skipf("%s is not installed, so the check cannot run here", name)
	}
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), env...)
	if stdin != "" {
		cmd.Stdin = strings.NewReader(stdin)
	}
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	err := cmd.Run()
	if err == nil {
		return out.String(), 0
	}
	exit, ok := err.(*exec.ExitError)
	if !ok {
		t.Fatalf("%s cannot be started: %v", name, err)
	}
	return out.String(), exit.ExitCode()
}

func repoRoot(t *testing.T) string {
	t.Helper()
	root, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	return root
}

func runScript(t *testing.T, p posts, args ...string) (string, int) {
	t.Helper()
	script := filepath.Join(repoRoot(t), "scripts", "link-posts.sh")
	return runCmd(t, p.dir, []string{"POSTS=" + p.path}, "bash", append([]string{script}, args...)...)
}

func writeKept(t *testing.T, path string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(keptBytes), 0o640); err != nil {
		t.Fatal(err)
	}
}

func mustBeKept(t *testing.T, path string) {
	t.Helper()
	info, err := os.Lstat(path)
	if err != nil {
		t.Fatalf("the file is gone: %v", err)
	}
	if !info.Mode().IsRegular() {
		t.Fatalf("the file is no longer a regular file: %v", info.Mode())
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != keptBytes {
		t.Fatalf("the bytes changed: %q", got)
	}
}

func TestLinkPostsRefusesARegularFileAndKeepsItsBytes(t *testing.T) {
	// arrange
	p := newPosts(t)
	writeKept(t, p.path)

	// act
	out, status := runScript(t, p, p.target)

	// assert
	if status == 0 {
		t.Fatalf("the script should refuse, and it passed: %s", out)
	}
	if !strings.Contains(out, "left as it is") {
		t.Fatalf("the refusal should say the file is left alone: %s", out)
	}
	mustBeKept(t, p.path)
}

func TestLinkPostsRefusesBeforeItAsksForAPath(t *testing.T) {
	// arrange
	p := newPosts(t)
	writeKept(t, p.path)

	// act: the path would come from standard input, and is a good one
	script := filepath.Join(repoRoot(t), "scripts", "link-posts.sh")
	cmd := exec.Command("bash", script)
	cmd.Dir = p.dir
	cmd.Env = append(os.Environ(), "POSTS="+p.path)
	cmd.Stdin = strings.NewReader(p.target + "\n")
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	err := cmd.Run()

	// assert
	if err == nil {
		t.Fatalf("the script should refuse: %s", out.String())
	}
	mustBeKept(t, p.path)
}

func TestLinkPostsStillCreatesAMissingLink(t *testing.T) {
	// arrange
	p := newPosts(t)

	// act
	out, status := runScript(t, p, p.target)

	// assert
	if status != 0 {
		t.Fatalf("the script failed with %d: %s", status, out)
	}
	got, err := os.Readlink(p.path)
	if err != nil {
		t.Fatalf("no link was made: %v", err)
	}
	want, _ := filepath.EvalSymlinks(p.target)
	if got != want {
		t.Fatalf("the link points at %q, want %q", got, want)
	}
}

func TestLinkPostsStillRepairsADanglingLink(t *testing.T) {
	// arrange
	p := newPosts(t)
	if err := os.Symlink(filepath.Join(p.dir, "gone"), p.path); err != nil {
		t.Fatal(err)
	}

	// act
	out, status := runScript(t, p, p.target)

	// assert
	if status != 0 {
		t.Fatalf("the script failed with %d: %s", status, out)
	}
	if info, err := os.Stat(p.path); err != nil || !info.IsDir() {
		t.Fatalf("posts should now reach a folder: %v", err)
	}
}

func TestLinkPostsLeavesAWorkingLinkAlone(t *testing.T) {
	// arrange
	p := newPosts(t)
	if err := os.Symlink(p.target, p.path); err != nil {
		t.Fatal(err)
	}

	// act
	out, status := runScript(t, p)

	// assert
	if status != 0 {
		t.Fatalf("the script failed with %d: %s", status, out)
	}
	if got, _ := os.Readlink(p.path); got != p.target {
		t.Fatalf("the link was changed to %q", got)
	}
}

func TestLinkPostsFailsWhenTheTargetIsNotAFolder(t *testing.T) {
	// arrange
	p := newPosts(t)

	// act
	out, status := runScript(t, p, filepath.Join(p.dir, "nowhere"))

	// assert
	if status == 0 {
		t.Fatalf("the script should fail: %s", out)
	}
	if _, err := os.Lstat(p.path); err == nil {
		t.Fatal("nothing should have been made")
	}
}

func TestMakeLinkAndSetupPropagateTheRefusal(t *testing.T) {
	for _, target := range []string{"link", "setup"} {
		t.Run(target, func(t *testing.T) {
			// arrange
			p := newPosts(t)
			writeKept(t, p.path)

			// act
			// a good path is offered on standard input, as setup would ask for it
			out, status := runCmdIn(t, repoRoot(t), nil, p.target+"\n", "make", target,
				"POSTS="+p.path, "TO="+p.target)

			// assert
			if status == 0 {
				t.Fatalf("make %s should fail: %s", target, out)
			}
			mustBeKept(t, p.path)
		})
	}
}

func TestMakeLinkStillMakesTheLink(t *testing.T) {
	// arrange
	p := newPosts(t)

	// act
	out, status := runCmd(t, repoRoot(t), nil, "make", "link", "POSTS="+p.path, "TO="+p.target)

	// assert
	if status != 0 {
		t.Fatalf("make link failed with %d: %s", status, out)
	}
	if _, err := os.Readlink(p.path); err != nil {
		t.Fatalf("no link was made: %v", err)
	}
}
