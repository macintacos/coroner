// Package icons is the one table of the icons coroner's forms and viewer draw: each kind of thing
// they mark has a Nerd Font glyph and an emoji.
package icons

import "strings"

// Kind is a kind of thing coroner marks with an icon.
type Kind int

// The kinds: the forms' fields and marks, and the evidence, comments and links the viewer counts.
const (
	Timeline Kind = iota
	Text
	Time
	End
	Approximate
	Zone
	Source
	Tag
	URL
	Author
	Attachment
	DryRun
	Event
	AnnotationKind
	Name
	Title
	Ref
	Evidence
	Comment
	Link
	Suggestion
	More
	Another
	New
	Existing
	kindCount
)

// Set is which icons coroner draws.
type Set int

const (
	// Emoji draw in every terminal, two cells wide.
	Emoji Set = iota
	// Glyphs are Nerd Font glyphs, one cell wide, for a terminal coroner can tell draws them.
	Glyphs
)

// String is s's name: glyphs or emoji.
func (s Set) String() string {
	if s == Glyphs {
		return "glyphs"
	}

	return "emoji"
}

// ParseSet is the set name names, or false when name is neither glyphs nor emoji.
func ParseSet(name string) (Set, bool) {
	switch name {
	case "glyphs":
		return Glyphs, true
	case "emoji":
		return Emoji, true
	}

	return Emoji, false
}

// Detect returns the set the terminal lookupEnv describes draws, from environment hints alone:
// Glyphs only where TERM_PROGRAM names a terminal that bundles the Nerd Font symbols, outside a
// multiplexer, which keeps its own TERM_PROGRAM or its parent's and may be reattached elsewhere.
func Detect(lookupEnv func(string) (string, bool)) Set {
	env := func(key string) string {
		value, _ := lookupEnv(key)
		return value
	}
	term, program := env("TERM"), env("TERM_PROGRAM")
	switch {
	case env("TMUX") != "", env("STY") != "", env("ZELLIJ") != "",
		strings.HasPrefix(term, "tmux"), strings.HasPrefix(term, "screen"):
		return Emoji
	case program == "ghostty", program == "WezTerm":
		return Glyphs
	}

	return Emoji
}

// Kinds is every kind, in the order declared.
func Kinds() []Kind {
	kinds := make([]Kind, 0, kindCount)
	for k := range kindCount {
		kinds = append(kinds, k)
	}

	return kinds
}

// Icon is k's icon in s.
func (s Set) Icon(k Kind) string {
	i := table()[k]
	if s == Glyphs {
		return i.glyph
	}

	return i.emoji
}

// Caps are the left and right rounded ends of a pill in s, or "" and "" where s draws none.
func (s Set) Caps() (string, string) {
	if s == Glyphs {
		return "\ue0b6", "\ue0b4"
	}

	return "", ""
}

type icon struct{ emoji, glyph string }

// table gives each kind its icon in each set. Every emoji has emoji presentation, so terminals
// draw it two cells wide without U+FE0F.
func table() [kindCount]icon {
	return [kindCount]icon{
		Timeline:       {emoji: "📒", glyph: "\uf02d"},
		Text:           {emoji: "📝", glyph: "\uf040"},
		Time:           {emoji: "🕒", glyph: "\uf017"},
		End:            {emoji: "⌛", glyph: "\uf253"},
		Approximate:    {emoji: "🤔", glyph: "\uf059"},
		Zone:           {emoji: "🌐", glyph: "\uf0ac"},
		Source:         {emoji: "📡", glyph: "\uf09e"},
		Tag:            {emoji: "🔖", glyph: "\uf02b"},
		URL:            {emoji: "🔗", glyph: "\uf0c1"},
		Author:         {emoji: "👤", glyph: "\uf007"},
		Attachment:     {emoji: "📎", glyph: "\uf0c6"},
		DryRun:         {emoji: "🧪", glyph: "\uf0c3"},
		Event:          {emoji: "📍", glyph: "\uf041"},
		AnnotationKind: {emoji: "🔎", glyph: "\uf002"},
		Name:           {emoji: "📛", glyph: "\uf2c1"},
		Title:          {emoji: "📄", glyph: "\uf016"},
		Ref:            {emoji: "🎫", glyph: "\uf145"},
		Evidence:       {emoji: "🧾", glyph: "\uf0f6"},
		Comment:        {emoji: "💬", glyph: "\uf075"},
		Link:           {emoji: "🔀", glyph: "\uf0ec"},
		Suggestion:     {emoji: "💡", glyph: "\uf0eb"},
		More:           {emoji: "🔧", glyph: "\uf0ad"},
		Another:        {emoji: "➕", glyph: "\uf067"},
		New:            {emoji: "✨", glyph: "\uf0d0"},
		Existing:       {emoji: "✅", glyph: "\uf058"},
	}
}
