package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A switch every command understands takes a Go boolean, written the same
// way wherever it stands. A value that is not one is a mistake in how the
// program was called: the code is 2, and nothing is run.
func TestAMalformedGlobalSwitchIsAUsageError(t *testing.T) {
	cases := []string{
		"--help=wat", "--quiet=wat", "-h=wat", "-q=wat", "-V=wat", "--version=wat",
		"-qh=wat", "-hq=wat", "-qV=wat", "--help=", "--quiet=yes", "--help=2",
	}
	for _, flag := range cases {
		t.Run(flag, func(t *testing.T) {
			// act
			var stdout, stderr bytes.Buffer
			code := run([]string{"version", flag}, &stdout, &stderr)

			// assert
			if code != 2 {
				t.Errorf("the code is %d, want 2 (out: %q, err: %q)",
					code, stdout.String(), stderr.String())
			}
			if !strings.Contains(stderr.String(), "not true or false") {
				t.Errorf("the message does not say what is wrong: %q", stderr.String())
			}
			if stdout.Len() != 0 {
				t.Errorf("the program said %q on the output, want nothing", stdout.String())
			}
		})
	}
}

// A malformed help or quiet switch must not let the command run: a command
// that writes would leave a trace, and the trace is looked for here.
func TestAMalformedGlobalSwitchDoesNotRunTheCommand(t *testing.T) {
	cases := [][]string{
		{"--help=wat"}, {"-h=wat"}, {"-qh=wat"}, {"-hq=wat"}, {"--quiet=wat"}, {"-q=wat"},
	}
	for _, flags := range cases {
		t.Run(strings.Join(flags, " "), func(t *testing.T) {
			// arrange: init writes a folder, so the folder is the sentinel
			sentinel := filepath.Join(t.TempDir(), "site")
			argv := append([]string{"init", sentinel}, flags...)

			// act
			var stdout, stderr bytes.Buffer
			code := run(argv, &stdout, &stderr)

			// assert
			if code != 2 {
				t.Errorf("the code is %d, want 2 (err: %q)", code, stderr.String())
			}
			if _, err := os.Stat(sentinel); !os.IsNotExist(err) {
				t.Errorf("the command ran: %s exists (stat error: %v)", sentinel, err)
			}
		})
	}
}

// The forms of a Go boolean are all good, wherever the switch stands, and
// false leaves the switch off.
func TestAGlobalSwitchTakesEveryFormOfABoolean(t *testing.T) {
	on := []string{"true", "TRUE", "True", "t", "T", "1"}
	off := []string{"false", "FALSE", "False", "f", "F", "0"}
	for _, v := range on {
		for _, flag := range []string{"--help=", "-h=", "--quiet=", "-q="} {
			cmd, err := readArgs([]string{"version", flag + v})
			if err != nil {
				t.Fatalf("%s%s: %v", flag, v, err)
			}
			name := "help"
			if strings.Contains(flag, "q") {
				name = "quiet"
			}
			if !cmd.bool(name) {
				t.Errorf("%s%s must be on", flag, v)
			}
		}
	}
	for _, v := range off {
		for _, flag := range []string{"--help=", "-h=", "--quiet=", "-q="} {
			cmd, err := readArgs([]string{"version", flag + v})
			if err != nil {
				t.Fatalf("%s%s: %v", flag, v, err)
			}
			if cmd.bool("help") || cmd.bool("quiet") {
				t.Errorf("%s%s must be off", flag, v)
			}
		}
	}
}

// In a group the value belongs to the last letter, as for a flag that takes
// one: -qh=false is -q and --help=false.
func TestAValueAfterAGroupBelongsToTheLastSwitch(t *testing.T) {
	// act
	cmd, err := readArgs([]string{"-qh=false"})

	// assert
	if err != nil {
		t.Fatal(err)
	}
	if !cmd.bool("quiet") {
		t.Error("-q in the group must be on")
	}
	if cmd.bool("help") {
		t.Error("-h in the group was given false and must be off")
	}
	cmd, err = readArgs([]string{"-qh=true"})
	if err != nil {
		t.Fatal(err)
	}
	if !cmd.bool("quiet") || !cmd.bool("help") {
		t.Error("-qh=true must turn both on")
	}
}

// help=false and quiet=false still run the command.
func TestAFalseGlobalSwitchStillRunsTheCommand(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := run([]string{"version", "--help=false", "-q=0"}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("the code is %d, want 0 (err: %q)", code, stderr.String())
	}
	if !strings.HasPrefix(stdout.String(), "baumkuchen ") {
		t.Errorf("the version was not said: %q", stdout.String())
	}
}
