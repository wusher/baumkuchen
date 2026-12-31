package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// The lint target repairs the code and then reports what is left. A tool that
// is installed and fails must fail the target; only a tool that is not there
// may be passed over, with a note. These tests run the real target against a
// PATH that holds nothing but stand-in tools, so what they see is what the
// Makefile does.

// stubTool writes a tool that records its arguments in the log and exits with
// the status named in the environment variable of the same name, upper-cased.
func stubTool(t *testing.T, dir, name string) {
	t.Helper()
	script := "#!/bin/sh\n" +
		"echo \"" + name + " $*\" >> \"$STUB_LOG\"\n" +
		"if [ \"" + name + "\" = go ] && [ \"$1\" != fix ]; then exit 0; fi\n" +
		"eval \"exit \\${STUB_EXIT_$(echo " + name + " | tr -c 'A-Za-z0-9\\n' _):-0}\"\n"
	if err := os.WriteFile(filepath.Join(dir, name), []byte(script), 0o755); err != nil {
		t.Fatalf("the stand-in %s cannot be written: %v", name, err)
	}
}

// runLint runs "make lint" with a PATH of stand-ins and the real tools the
// Makefile itself needs. It returns the output, the exit status and the log of
// the stand-in calls.
func runLint(t *testing.T, stubs []string, exits map[string]string) (string, int, string) {
	t.Helper()
	bin := t.TempDir()
	for _, need := range []string{"make", "sh", "awk", "git", "date", "tr", "sed"} {
		path, err := exec.LookPath(need)
		if err != nil {
			t.Skipf("%s is not installed, so the target cannot run here", need)
		}
		if err := os.Symlink(path, filepath.Join(bin, need)); err != nil {
			t.Fatalf("the link to %s cannot be made: %v", need, err)
		}
	}
	for _, name := range stubs {
		stubTool(t, bin, name)
	}
	log := filepath.Join(t.TempDir(), "calls.log")

	cmd := exec.Command("make", "lint")
	cmd.Env = []string{"PATH=" + bin, "HOME=" + t.TempDir(), "STUB_LOG=" + log}
	for tool, status := range exits {
		cmd.Env = append(cmd.Env, "STUB_EXIT_"+tool+"="+status)
	}
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	err := cmd.Run()
	status := 0
	if err != nil {
		exit, ok := err.(*exec.ExitError)
		if !ok {
			t.Fatalf("make cannot be started: %v", err)
		}
		status = exit.ExitCode()
	}
	calls, _ := os.ReadFile(log)
	return out.String(), status, string(calls)
}

const absentNote = "note: golangci-lint is not installed, gofmt and vet only"

func TestLintPassesWhenEveryToolPasses(t *testing.T) {
	// act
	out, status, calls := runLint(t, []string{"gofmt", "go", "golangci-lint"}, nil)

	// assert
	if status != 0 {
		t.Fatalf("the target failed with %d: %s", status, out)
	}
	if strings.Contains(out, absentNote) {
		t.Errorf("the note about a missing linter is given while it is installed: %s", out)
	}
	if !strings.Contains(calls, "golangci-lint run --fix ./...") {
		t.Errorf("the installed linter did not run: %q", calls)
	}
}

func TestLintFailsWhenTheInstalledLinterFails(t *testing.T) {
	// act
	out, status, calls := runLint(t, []string{"gofmt", "go", "golangci-lint"},
		map[string]string{"golangci_lint": "3"})

	// assert
	if status == 0 {
		t.Fatalf("the target passed although the installed linter failed: %s", out)
	}
	if strings.Contains(out, absentNote) {
		t.Errorf("a failing linter is called not installed: %s", out)
	}
	if strings.Contains(calls, "go vet") {
		t.Errorf("the target went on to vet after the linter failed: %q", calls)
	}
}

func TestLintPassesWithANoteWhenTheLinterIsAbsent(t *testing.T) {
	// act
	out, status, calls := runLint(t, []string{"gofmt", "go"}, nil)

	// assert
	if status != 0 {
		t.Fatalf("the target failed with %d: %s", status, out)
	}
	if !strings.Contains(out, absentNote) {
		t.Errorf("the note about the missing linter is not given: %s", out)
	}
	if !strings.Contains(calls, "go vet ./...") {
		t.Errorf("the vet did not run after the note: %q", calls)
	}
}

func TestLintFailsWhenGoFixFails(t *testing.T) {
	// act
	out, status, calls := runLint(t, []string{"gofmt", "go", "golangci-lint"},
		map[string]string{"go": "2"})

	// assert
	if status == 0 {
		t.Fatalf("the target passed although go fix failed: %s", out)
	}
	if strings.Contains(calls, "golangci-lint") || strings.Contains(calls, "go vet") {
		t.Errorf("the target went on after go fix failed: %q", calls)
	}
}

func TestHelpListsPostTargets(t *testing.T) {
	if _, err := exec.LookPath("make"); err != nil {
		t.Skip("make is not installed")
	}
	out, err := exec.Command("make", "help").Output()
	if err != nil {
		t.Fatal(err)
	}
	listed := make(map[string]bool)
	for _, line := range strings.Split(string(out), "\n") {
		if fields := strings.Fields(line); len(fields) > 0 {
			listed[fields[0]] = true
		}
	}
	if listed["new"] {
		t.Error("help still lists the draft target")
	}
	for _, target := range []string{"link", "audit", "stats"} {
		if !listed[target] {
			t.Errorf("help is missing %s", target)
		}
	}
}
