package blog

import (
	"strings"
	"testing"
)

// A long fence holds a shorter one, and a heading line inside it, as plain
// text. Only the long fence's own closing line ends it.
const longFencePost = "---\ndate: 2026-05-04\n---\n\n# A Title\n\n# Sentence\n\nOne line.\n\n" +
	"# Paragraph\n\n" +
	"The example:\n\n" +
	"````markdown\n" +
	"```go\nfmt.Println(1)\n```\n\n" +
	"```markdown\n# Short\n\nnot a depth\n```\n" +
	"````\n\n" +
	"After the example.\n\n" +
	"# Short\n\nThe genuine short.\n"

func TestALongFenceKeepsAShorterFenceAndAHeadingAsText(t *testing.T) {
	// arrange
	path := write(t, t.TempDir(), "long.md", longFencePost)

	// act
	p, err := ParsePost(path)

	// assert
	if err != nil {
		t.Fatal(err)
	}
	var para, short string
	for _, l := range p.Levels {
		switch l.Label {
		case "Paragraph":
			para = string(l.HTML)
		case "Short":
			short = string(l.HTML)
		}
	}
	if !strings.Contains(para, "# Short") || !strings.Contains(para, "not a depth") {
		t.Errorf("the example lost its heading line:\n%s", para)
	}
	if !strings.Contains(para, "fmt.Println(1)") || !strings.Contains(para, "After the example.") {
		t.Errorf("the example or the text after it is wrong:\n%s", para)
	}
	if strings.Contains(short, "not a depth") || !strings.Contains(short, "The genuine short.") {
		t.Errorf("the Short depth is not only the genuine one:\n%s", short)
	}
	if len(p.Duplicates) != 0 {
		t.Errorf("the heading in the example was counted as a depth: %v", p.Duplicates)
	}
}

func TestTheCheckDoesNotCountAHeadingInsideALongFence(t *testing.T) {
	// arrange
	dir := t.TempDir()
	write(t, dir, "long.md", longFencePost)
	site := testSite(t, dir)

	// act
	report := site.Check()

	// assert
	for _, f := range report.Findings {
		if f.Kind == KindDuplicateDepth {
			t.Errorf("the check counted the example's heading as a depth: %+v", f)
		}
	}
}

func TestAFenceClosesOnlyOnTheSameCharacterAndAtLeastTheSameLength(t *testing.T) {
	cases := map[string]string{
		"a tilde fence inside a backtick one":  "````\n~~~\n# Short\n~~~\n````\n",
		"a shorter backtick run":               "````\n```\n# Short\n```\n````\n",
		"a longer closing fence":               "```\n# Short\n`````\n",
		"a tilde fence holds a backtick fence": "~~~~\n```\n# Short\n```\n~~~~\n",
	}
	for name, example := range cases {
		t.Run(name, func(t *testing.T) {
			// arrange
			path := write(t, t.TempDir(), "f.md",
				"# T\n\n# Paragraph\n\n"+example+"\nafter\n\n# Short\n\nreal\n")

			// act
			p, err := ParsePost(path)

			// assert
			if err != nil {
				t.Fatal(err)
			}
			if len(p.Duplicates) != 0 {
				t.Errorf("a heading in the example became a depth: %v", p.Duplicates)
			}
		})
	}
}

func TestAnIndentedHeadingIsCodeNotADepth(t *testing.T) {
	// arrange
	path := write(t, t.TempDir(), "i.md",
		"# T\n\n# Paragraph\n\nText.\n\n    # Short\n\n# Short\n\nreal\n")

	// act
	p, err := ParsePost(path)

	// assert
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Duplicates) != 0 {
		t.Errorf("an indented line was counted as a depth: %v", p.Duplicates)
	}
}
