package blog

import (
	"bytes"
	"fmt"
	"strings"
)

var linkLabel = strings.NewReplacer(`\`, `\\`, "[", `\[`, "]", `\]`)

// llmsText follows the public index even when the preview shows drafts.
func (s *Site) llmsText() ([]byte, error) {
	if LLMSOff(s.llmsEnabled, s.blockRobots) != "" {
		return nil, nil
	}
	line := func(text string) string {
		return strings.Join(strings.Fields(text), " ")
	}
	var body bytes.Buffer
	fmt.Fprintf(&body, "# %s\n\n> %s\n", line(s.title), line(s.description))
	section := func(name string, posts []*Post) {
		if len(posts) == 0 {
			return
		}
		fmt.Fprintf(&body, "\n## %s\n\n", name)
		for _, p := range posts {
			title := linkLabel.Replace(line(p.Title))
			fmt.Fprintf(&body, "- [%s](%s): %s\n", title, s.AbsoluteURL(PostPath(p.Slug)), line(p.Description()))
		}
	}
	pages, posts := splitPinned(s.store.Published())
	section("Pages", pages)
	section("Posts", posts)
	return body.Bytes(), nil
}
