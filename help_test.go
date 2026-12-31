package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The help is a contract: what it says is what the program does. The golden
// file holds it, so a change to the help is a change on purpose and not by
// accident.
func TestTheHelpMatchesTheGolden(t *testing.T) {
	// arrange
	golden, err := os.ReadFile(filepath.Join("testdata", "help.golden"))
	if err != nil {
		t.Fatalf("the golden file cannot be read: %v", err)
	}

	// act
	var got bytes.Buffer
	for _, command := range []string{"", "serve", "build", "bundle", "check", "doctor", "init", "new", "llm", "version", "help"} {
		heading := "===== baumkuchen (no command) --help =====\n"
		if command != "" {
			heading = fmt.Sprintf("===== baumkuchen %s --help =====\n", command)
		}
		got.WriteString(heading)
		argv := []string{"--help"}
		if command != "" {
			argv = []string{command, "--help"}
		}
		var stdout, stderr bytes.Buffer
		if code := run(argv, &stdout, &stderr); code != 0 {
			t.Fatalf("the help of %s gave the code %d (the error stream said: %s)",
				command, code, stderr.String())
		}
		got.WriteString(strings.TrimRight(stdout.String(), "\n"))
		got.WriteString("\n")
	}

	// assert
	if got.String() != string(golden) {
		t.Errorf("the help is not the one in the golden file:\n%s", got.String())
	}
}

func TestBuildHelpListsRobots(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := run([]string{"build", "--help"}, &stdout, &stderr); code != 0 {
		t.Fatal(stderr.String())
	}
	if !strings.Contains(stdout.String(), "--robots RULE") {
		t.Error("build help is missing --robots")
	}
}

func TestTheHelpPointsLLMsToTheGuide(t *testing.T) {
	for _, c := range commandList() {
		got := commandUsage(c.name)
		if c.name == "llm" {
			if strings.Contains(got, llmHint) {
				t.Error("the help of llm points to itself")
			}
			continue
		}
		if !strings.HasSuffix(got, "\n\n"+llmHint+"\n") {
			t.Errorf("the help of %s does not end with the message:\n%s", c.name, got)
		}
	}
	first := "baumkuchen — a blog that carries the same idea at up to five lengths\n\n"
	if !strings.HasPrefix(programUsage(), first+llmHint+"\n\nUsage:\n") {
		t.Errorf("the program help does not have the message before Usage:\n%s", programUsage())
	}
	for _, argv := range [][]string{{"--help"}, {"-h"}, {"help"}} {
		var stdout, stderr bytes.Buffer
		if code := run(argv, &stdout, &stderr); code != 0 {
			t.Fatalf("%v gave the code %d: %s", argv, code, stderr.String())
		}
		if !strings.Contains(stdout.String(), llmHint) {
			t.Errorf("%v does not show the message", argv)
		}
	}
}

func TestTheReadmeKeepsTheSettingsSentenceWithLLM(t *testing.T) {
	data, err := os.ReadFile("README.md")
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	if strings.Contains(text, "This command works even without a settings file.") {
		t.Error(`the README says "This command" where it means baumkuchen llm`)
	}
	if !strings.Contains(strings.Join(strings.Fields(text), " "), "`baumkuchen llm` works even without a settings file.") {
		t.Error("the README does not say that baumkuchen llm works without a settings file")
	}
	for i, line := range strings.Split(text, "\n") {
		if strings.Contains(line, "llm") && len(line) > 80 && !strings.HasPrefix(line, "|") {
			t.Errorf("README line %d is %d characters long", i+1, len(line))
		}
	}
}
