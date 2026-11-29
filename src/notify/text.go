package notify

import (
	"html"
	"strings"
	"unicode"
)

// Clean turns a notification summary or body into plain text: it drops
// markup tags, decodes the usual HTML entities, collapses whitespace and
// limits the result by runes.
func Clean(text string, limit int) string {
	var b strings.Builder
	inTag := false
	for _, r := range text {
		switch {
		case r == '<':
			inTag = true
		case r == '>':
			inTag = false
		case !inTag:
			b.WriteRune(r)
		}
	}
	out := html.UnescapeString(b.String())
	out = strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) {
			return ' '
		}
		return r
	}, out)
	out = strings.Join(strings.Fields(out), " ")
	if limit > 0 {
		runes := []rune(out)
		if len(runes) > limit {
			out = string(runes[:limit])
		}
	}
	return strings.TrimSpace(out)
}
