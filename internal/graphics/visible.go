package graphics

import (
	"fmt"
	"strings"
	"unicode"
)

// Visible is s with tab, LF and CR as \t, \n and \r, every other C0 control and DEL as \xNN and
// every C1 control as \uNNNN, so stored text shows an escape sequence or a control as text and
// never moves the cursor or sends the terminal a sequence.
func Visible(s string) string {
	if !strings.ContainsFunc(s, unicode.IsControl) {
		return s
	}

	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		switch {
		case r == '\t':
			b.WriteString(`\t`)
		case r == '\n':
			b.WriteString(`\n`)
		case r == '\r':
			b.WriteString(`\r`)
		case r < 0x20 || r == 0x7f:
			fmt.Fprintf(&b, `\x%02x`, r)
		case r >= 0x80 && r <= 0x9f:
			fmt.Fprintf(&b, `\u%04x`, r)
		default:
			b.WriteRune(r)
		}
	}

	return b.String()
}
