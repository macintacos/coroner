package viewer

import (
	"cmp"
	"mime"
	"path"
	"strconv"
	"strings"
	"unicode"

	tea "charm.land/bubbletea/v2"

	"github.com/macintacos/coroner/internal/timeline"
)

// openedMsg is the result of opening attachment.
type openedMsg struct {
	attachment timeline.Attachment
	err        error
}

// eventAttachments are the attachments on the event with id and its annotations, in the order the
// detail shows them: each annotation's, then the event's own.
func (m Model) eventAttachments(id string) []timeline.Attachment {
	var owned []timeline.Attachment
	for _, a := range m.annotations[id] {
		owned = append(owned, m.attachments[a.ID]...)
	}

	return append(owned, m.attachments[id]...)
}

// attachmentNumbers are the numbers each listed event's attachments show, padded to the widest of
// that event's, or "" for an event's only attachment, keyed by attachment id.
func (m Model) eventAttachmentNumbers() map[string]string {
	numbers := map[string]string{}
	for _, e := range m.snapshot.Events {
		attachments := m.eventAttachments(e.ID)
		width := len(strconv.Itoa(len(attachments)))
		for i, a := range attachments {
			numbers[a.ID] = ""
			if len(attachments) > 1 {
				numbers[a.ID] = pad(strconv.Itoa(i+1), width)
			}
		}
	}

	return numbers
}

// fileName is filename as the name of one file, never a path or an option: the part after its
// last / or \, without leading dots, dashes and spaces, each control character as _.
func fileName(filename string) string {
	name := filename[strings.LastIndexAny(filename, `/\`)+1:]
	name = strings.TrimLeft(name, ".- ")

	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return '_'
		}
		return r
	}, name)
}

// openable reports whether a file called name with media type mediaType is a kind o opens: its
// extension picks the app and its type must agree, parameters ignored.
func openable(name, mediaType string) bool {
	t, _, err := mime.ParseMediaType(mediaType)
	if err != nil {
		return false
	}
	switch strings.ToLower(path.Ext(name)) {
	case ".png":
		return t == "image/png"
	case ".jpg", ".jpeg":
		return t == "image/jpeg"
	case ".gif":
		return t == "image/gif"
	case ".webp":
		return t == "image/webp"
	case ".pdf":
		return t == "application/pdf"
	case ".json":
		return t == "application/json"
	case ".txt", ".log":
		return t == "text/plain"
	}

	return false
}

// openName is the name a's file opens under: its filename as one file's name, or its id when
// that leaves nothing.
func openName(a timeline.Attachment) string {
	return cmp.Or(fileName(a.Filename), a.ID)
}

// opens reports whether o opens a rather than showing the command that exports it.
func (m Model) opens(a timeline.Attachment) bool {
	return m.opts.Open != nil && openable(openName(a), a.MIME)
}

// exportCommand is the command that saves a to a file called name.
func exportCommand(a timeline.Attachment, name string) string {
	return "coroner attachment export " + shellQuote(a.ID) + " -o " + shellQuote(name)
}

// openCursor opens the cursor event's attachment, or, when it has several, expands it and asks
// which.
func (m Model) openCursor() (tea.Model, tea.Cmd) {
	if len(m.snapshot.Events) == 0 {
		return m, nil
	}

	id := m.snapshot.Events[m.cursor].ID
	attachments := m.eventAttachments(id)
	switch len(attachments) {
	case 0:
		return m.say(statusMessage{text: "No attachments on this event."}), nil
	case 1:
		return m.open(attachments[0])
	}

	m.expanded[id] = true
	m, read := m.render().readImages()
	next, focus := m.openPrompt(attachmentPrompt, "")

	return next, tea.Batch(read, focus)
}

// openNumber opens the cursor event's attachment numbered value in its detail.
func (m Model) openNumber(value string) (tea.Model, tea.Cmd) {
	if value == "" || len(m.snapshot.Events) == 0 {
		return m, nil
	}

	attachments := m.eventAttachments(m.snapshot.Events[m.cursor].ID)
	n, err := strconv.Atoi(value)
	if err != nil || n < 1 || n > len(attachments) {
		return m.say(statusMessage{text: "Type an attachment's number, 1 to " + strconv.Itoa(len(attachments)) + ".", failed: true}), nil
	}

	return m.open(attachments[n-1])
}

// open returns the command that reads a and opens it, or says how to export a where o does not
// open it.
func (m Model) open(a timeline.Attachment) (Model, tea.Cmd) {
	name := openName(a)
	export := "To save " + oneLine(name) + ", run: " + oneLine(exportCommand(a, name))
	if m.opts.Open == nil {
		return m.say(statusMessage{text: "No app can open files from this terminal. " + export}), nil
	}
	if !openable(name, a.MIME) {
		return m.say(statusMessage{text: "o opens only images, text, JSON, PDFs and logs. " + export}), nil
	}

	read, openFile, log := m.opts.Read, m.opts.Open, m.opts.Log
	return m, func() tea.Msg {
		content, err := read(a)
		if err == nil {
			err = openFile(name, content)
		}
		switch {
		case log == nil:
		case err != nil:
			log.Debug("attachment not opened", "attachment", a.ID, "sha256", a.SHA256, "error", err)
		default:
			log.Info("attachment opened", "attachment", a.ID, "size", a.Size, "sha256", a.SHA256)
		}
		return openedMsg{attachment: a, err: err}
	}
}

// opened says whether msg's attachment opened.
func (m Model) opened(msg openedMsg) Model {
	name := openName(msg.attachment)
	if msg.err != nil {
		text := "Couldn't open " + name + ": " + msg.err.Error() + ". To save it, run: " + exportCommand(msg.attachment, name)
		return m.say(statusMessage{text: oneLine(text), failed: true})
	}

	return m.say(statusMessage{text: oneLine("Opened " + name + ".")})
}
