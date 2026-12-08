package timeline

import "time"

// LinkKind says how the event a link leaves relates to the event it reaches.
type LinkKind string

// Link kinds. Their values are stored and exported verbatim.
const (
	// LinkLedTo means the from event led to the to event.
	LinkLedTo LinkKind = "led_to"
	// LinkSameAs means both events record the same moment, as two sources saw it.
	LinkSameAs LinkKind = "same_as"
	// LinkCopiedFrom means the from event was copied from the to event.
	LinkCopiedFrom LinkKind = "copied_from"
)

// Valid reports whether k is a known link kind.
func (k LinkKind) Valid() bool {
	switch k {
	case LinkLedTo, LinkSameAs, LinkCopiedFrom:
		return true
	}

	return false
}

// Link is a directed, typed connection from one event to another, in the same timeline or
// another.
type Link struct {
	ID          string
	FromEventID string
	ToEventID   string
	Kind        LinkKind
	CreatedAt   time.Time
	// Author is the person who added the link; nil when unknown.
	Author *string
}

// LinkEnd is the event at one end of a link as a reader names it: its id, its timeline's id and
// name, its seq and its text.
type LinkEnd struct {
	EventID, TimelineID, TimelineName string
	Seq                               int64
	Text                              string
}

// LinkEnds is a link with the events at both its ends.
type LinkEnds struct {
	Link     Link
	From, To LinkEnd
}

// Validate reports every way l breaks the domain rules, or nil.
func (l Link) Validate() error {
	var errs []error
	if !l.Kind.Valid() {
		errs = append(errs, problem("kind", RuleUnknown, "link kind %q: must be %q, %q or %q", l.Kind, LinkLedTo, LinkSameAs, LinkCopiedFrom))
	}
	if l.FromEventID == l.ToEventID {
		errs = append(errs, problem("to_event_id", RuleSelfLink, "link: an event cannot link to itself"))
	}
	errs = append(errs, validateOptionalUTF8("author", l.Author))

	return join(errs...)
}
