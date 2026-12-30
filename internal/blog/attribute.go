package blog

import (
	"bytes"
	"html"
	"regexp"
	"strings"

	"github.com/yuin/goldmark/util"
)

var attributeRef = regexp.MustCompile(`^&(?:#[0-9]+;?|#[xX][0-9a-fA-F]+;?|[a-zA-Z][a-zA-Z0-9]*;?)`)

// attributeReference returns the decoded reference and its width in the HTML,
// including a literal ampersand when no reference matches.
func attributeReference(value []byte) (string, int) {
	ref := attributeRef.Find(value)
	if ref == nil {
		return "&", 1
	}
	raw := string(ref)
	name, terminated := strings.CutSuffix(raw[1:], ";")
	if name[0] == '#' {
		// Go needs a semicolon for short numeric references like &#9.
		return html.UnescapeString("&" + name + ";"), len(ref)
	}

	// The regexp takes all letters and digits. A shorter match (like
	// &not in &notit;) would be followed by a letter or digit, so it
	// cannot be a reference in an attribute.
	entity, ok := util.LookUpHTML5EntityByName(name)
	if !ok {
		return "&", 1
	}
	decoded := string(entity.Characters)
	if !terminated {
		if len(value) > len(ref) && value[len(ref)] == '=' {
			return "&", 1
		}
		// Only legacy names can omit the semicolon.
		if html.UnescapeString(raw) != decoded {
			return "&", 1
		}
	}
	return decoded, len(ref)
}

// attributeByte reads an ASCII character and its width in the original HTML.
// Only ASCII can separate candidates or mark a root or another host.
func attributeByte(value []byte) (byte, int) {
	if len(value) == 0 {
		return 0, 0
	}
	if value[0] == '&' {
		if decoded, width := attributeReference(value); len(decoded) == 1 {
			return decoded[0], width
		}
	}
	return value[0], 1
}

func unescapeAttribute(value []byte) string {
	var out strings.Builder
	for {
		i := bytes.IndexByte(value, '&')
		if i < 0 {
			out.Write(value)
			return out.String()
		}
		out.Write(value[:i])
		value = value[i:]
		decoded, width := attributeReference(value)
		out.WriteString(decoded)
		value = value[width:]
	}
}
