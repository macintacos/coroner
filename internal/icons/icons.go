// Package icons is the one table of the icons coroner's forms and viewer draw: each kind of thing
// they mark has a Nerd Font glyph and an emoji.
package icons

// Kind is a kind of thing coroner marks with an icon.
type Kind int

// The kinds: the forms' fields, and the evidence, comments and links the viewer counts.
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
)

// Set is which icons coroner draws.
type Set int

const (
	// Emoji draw in every terminal, two cells wide.
	Emoji Set = iota
	// Glyphs are Nerd Font glyphs, one cell wide, for a terminal coroner can tell draws them.
	Glyphs
)

// Kinds is every kind, in the order declared.
func Kinds() []Kind {
	kinds := make([]Kind, 0, Link+1)
	for k := range Link + 1 {
		kinds = append(kinds, k)
	}

	return kinds
}

// Icon is k's icon in s.
func (s Set) Icon(k Kind) string {
	return table()[k][s]
}

// Caps are the left and right rounded ends of a pill in s, or "" and "" where s draws none.
func (s Set) Caps() (string, string) {
	if s == Glyphs {
		return "\ue0b6", "\ue0b4"
	}

	return "", ""
}

// table gives each kind its icon in each set. Every emoji has emoji presentation, so terminals
// draw it two cells wide without U+FE0F.
func table() map[Kind][2]string {
	return map[Kind][2]string{
		Timeline:       {"📒", "\uf02d"},
		Text:           {"📝", "\uf040"},
		Time:           {"🕒", "\uf017"},
		End:            {"⌛", "\uf253"},
		Approximate:    {"🤔", "\uf059"},
		Zone:           {"🌐", "\uf0ac"},
		Source:         {"📡", "\uf09e"},
		Tag:            {"🔖", "\uf02b"},
		URL:            {"🔗", "\uf0c1"},
		Author:         {"👤", "\uf007"},
		Attachment:     {"📎", "\uf0c6"},
		DryRun:         {"🧪", "\uf0c3"},
		Event:          {"📍", "\uf041"},
		AnnotationKind: {"🔎", "\uf002"},
		Name:           {"📛", "\uf2c1"},
		Title:          {"📄", "\uf016"},
		Ref:            {"🎫", "\uf145"},
		Evidence:       {"🧾", "\uf0f6"},
		Comment:        {"💬", "\uf075"},
		Link:           {"🔀", "\uf0ec"},
	}
}
