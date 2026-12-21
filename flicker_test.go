package main

import (
	"strings"
	"testing"
)

// A depth the server hides must stay hidden from the first paint: the
// flow-root rule would show it again, so the hidden rule must come after it.
func TestHiddenDepthsStayHiddenBeforeTheScriptRuns(t *testing.T) {
	// arrange
	css := read(t, "static/style.css")

	// act
	flow := strings.Index(css, ".level { display: flow-root; }")
	hidden := strings.Index(css, ".level[hidden] { display: none; }")

	// assert
	if flow < 0 {
		t.Fatal("no .level flow-root rule in static/style.css")
	}
	if hidden < 0 {
		t.Fatal("no .level[hidden] display: none rule in static/style.css")
	}
	if hidden < flow {
		t.Error(".level[hidden] must come after the flow-root rule")
	}
}

// The head script must not add the js class. An early js makes the active
// depth absolute before #levels has a height, so the text lies over the footer.
func TestHeadScriptDoesNotAddTheJsClass(t *testing.T) {
	// arrange
	layout := read(t, "templates/layout.html")

	// act
	head, _, ok := strings.Cut(layout, "</head>")

	// assert
	if !ok {
		t.Fatal("no </head> in templates/layout.html")
	}
	if strings.Contains(head, "classList.add('js')") {
		t.Error("the head script adds the js class")
	}
}
