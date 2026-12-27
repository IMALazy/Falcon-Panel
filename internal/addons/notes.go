package addons

import (
	"html"
	"regexp"
	"strings"
)

var (
	noteHidden = regexp.MustCompile(`(?is)<(script|style)\b.*?</(script|style)>|<!--.*?-->`)
	noteItem   = regexp.MustCompile(`(?i)<li\b[^>]*>`)
	noteTitle  = regexp.MustCompile(`(?i)<h[1-6]\b[^>]*>`)
	noteBreak  = regexp.MustCompile(`(?i)<br\s*/?>|</(p|div|h[1-6]|li|ul|ol|tr|blockquote|pre)>`)
	// Only names of real tags, since "<player>" may be part of the text.
	noteTag   = regexp.MustCompile(`(?i)</?(a|abbr|b|big|blockquote|center|cite|code|dd|del|details|div|dl|dt|em|font|hr|i|iframe|img|ins|kbd|ol|p|pre|q|s|small|span|strike|strong|sub|summary|sup|table|tbody|td|th|thead|tr|tt|u|ul|video|source)\b[^>]*>`)
	noteEmpty = regexp.MustCompile(`\n\s*\n\s*(\n\s*)+`)
)

const longestNotes = 20000

// plain turns a changelog into text without any HTML. The light Markdown that
// stays is for the interface to show.
func plain(s string) string {
	if len(s) > 10*longestNotes {
		s = s[:10*longestNotes]
	}
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = noteHidden.ReplaceAllString(s, "")
	s = noteItem.ReplaceAllString(s, "\n- ")
	s = noteTitle.ReplaceAllString(s, "\n# ")
	s = noteBreak.ReplaceAllString(s, "\n")
	s = noteTag.ReplaceAllString(s, "")
	s = strings.ReplaceAll(html.UnescapeString(s), "\u00a0", " ")
	s = strings.TrimSpace(noteEmpty.ReplaceAllString(s, "\n\n"))
	if len(s) > longestNotes {
		s = s[:longestNotes] + "..."
	}
	return strings.ToValidUTF8(s, "")
}
