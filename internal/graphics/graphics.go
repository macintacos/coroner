// Package graphics decides whether a terminal can show images inline and builds what it sends
// one: the Kitty graphics escape sequences, the placeholder cells an image shows through, and
// the text that stands in for an image where none can show, and Visible, how stored text shows
// on a terminal without sending it a sequence. It does no I/O.
package graphics

import (
	"strconv"
	"strings"
)

// Protocol is how a terminal can show an image.
type Protocol int

const (
	// None shows no image: a placeholder text stands in for it.
	None Protocol = iota
	// Kitty shows an image through Kitty graphics Unicode placeholders, text cells a program
	// redraws like any other.
	Kitty
)

// String is p's name: none or kitty.
func (p Protocol) String() string {
	if p == Kitty {
		return "kitty"
	}

	return "none"
}

// Detect returns the protocol the terminal lookupEnv describes can show images through, from
// environment hints alone. A multiplexer shows none, since it swallows graphics escapes unless
// configured to pass them through. So does any TERM_PROGRAM other than Ghostty or iTerm2, since a
// terminal started from kitty or Ghostty, such as VS Code's, inherits their hints.
func Detect(lookupEnv func(string) (string, bool)) Protocol {
	term := env(lookupEnv, "TERM")
	program := env(lookupEnv, "TERM_PROGRAM")
	switch {
	case env(lookupEnv, "TMUX") != "", env(lookupEnv, "STY") != "", env(lookupEnv, "ZELLIJ") != "",
		strings.HasPrefix(term, "tmux"), strings.HasPrefix(term, "screen"):
		return None
	case program != "" && program != "ghostty" && program != "iTerm.app":
		return None
	case env(lookupEnv, "KITTY_WINDOW_ID") != "", term == "xterm-kitty", program == "ghostty", term == "xterm-ghostty":
		return Kitty
	case program == "iTerm.app" && iTermHasKittyPlaceholders(env(lookupEnv, "TERM_PROGRAM_VERSION")),
		env(lookupEnv, "LC_TERMINAL") == "iTerm2" && iTermHasKittyPlaceholders(env(lookupEnv, "LC_TERMINAL_VERSION")):
		return Kitty
	}

	return None
}

func env(lookupEnv func(string) (string, bool), key string) string {
	value, _ := lookupEnv(key)
	return value
}

// iTermHasKittyPlaceholders reports whether iTerm2 version, such as 3.7.1 or 3.7.0beta6, is 3.7
// or later.
func iTermHasKittyPlaceholders(version string) bool {
	majorText, rest, _ := strings.Cut(version, ".")
	minorText, _, _ := strings.Cut(rest, ".")
	major, err := strconv.Atoi(majorText)
	if err != nil {
		return false
	}
	minor, err := strconv.Atoi(minorText)
	if err != nil {
		return major > 3
	}

	return major > 3 || major == 3 && minor >= 7
}
