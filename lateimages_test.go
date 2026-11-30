package main

import (
	"os"
	"strings"
	"testing"
)

// The box around the depths is held at the height of the depth on screen. A
// picture with no size of its own arrives after that height was read, and the
// box, and the footer under it, stay at the old height. The script therefore
// watches the depth on screen and reads its height again, and listens to no
// depth that is put away. The proof that the footer moves is a real-browser
// run; this test keeps the source from losing the watch.
func TestTheBoxFollowsThePictureThatArrivesLate(t *testing.T) {
	b, err := os.ReadFile("static/app.js")
	if err != nil {
		t.Fatal(err)
	}
	js := string(b)

	for _, want := range []string{
		"watcher = new ResizeObserver(refit)",
		"watcher.disconnect();\n    watcher.observe(el);",
		"if (moving) return;",
		"if (levels[cur].contains(e.target)) refit();",
		"window.addEventListener('pagehide', function () { watcher.disconnect(); });",
		"moving = false;",
	} {
		if !strings.Contains(js, want) {
			t.Errorf("static/app.js lacks %q", want)
		}
	}
	// only the depth on screen is observed: never every depth at once
	if strings.Contains(js, "levels.forEach(function (el) { watcher.observe") {
		t.Error("every depth is watched; only the one on screen may be")
	}
}
