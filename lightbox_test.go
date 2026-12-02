package main

import (
	"os"
	"strings"
	"testing"
)

// The pictures in a post are buttons, and a button is named by its label. A
// label that is the same on every picture hides what each one shows, and it
// replaces the alt text. The browser run of this is a real-browser check; this
// test keeps the source from going back to one fixed label.
func TestThePictureButtonsAreNamedForWhatTheyShow(t *testing.T) {
	b, err := os.ReadFile("static/app.js")
	if err != nil {
		t.Fatal(err)
	}
	js := string(b)

	if strings.Contains(js, "img.setAttribute('aria-label', 'See the picture full screen');") {
		t.Error("every picture button has the same name; it must include what the picture shows")
	}
	for _, want := range []string{
		"function describe(img)",
		"'See the picture full screen' + (what ? ': ' + what : '')",
		"lb.setAttribute('aria-label', describe(img) || 'The picture')",
	} {
		if !strings.Contains(js, want) {
			t.Errorf("static/app.js lacks %q", want)
		}
	}
}

// While a picture is open full screen, the arrow keys must not change the
// reading depth under it. The rendered-browser check is scripts/lightbox-browser.mjs;
// this test keeps the guard in the source.
func TestTheDepthKeysWaitWhileThePictureIsOpen(t *testing.T) {
	b, err := os.ReadFile("static/app.js")
	if err != nil {
		t.Fatal(err)
	}
	js := string(b)
	for _, want := range []string{
		"document.documentElement.classList.contains('lb-open')",
		"if (lightboxOpen()) return;",
	} {
		if !strings.Contains(js, want) {
			t.Errorf("static/app.js lacks %q", want)
		}
	}
	if strings.Count(js, "if (lightboxOpen()) return;") < 2 {
		t.Error("both the arrow-key handler and moveTo must stand back while the picture is open")
	}
}
