package notify

import (
	"fmt"
	"github.com/OlegGitH/Rori/internal/sentinel"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/OlegGitH/Rori/internal/state"
)

// clean makes text from the log safe for a one-line field: control characters
// and line breaks become spaces, and the result is clipped.
func clean(text string, limit int) string {
	text = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || r == ' ' || r == ' ' {
			return ' '
		}
		return r
	}, text)
	text = strings.Join(strings.Fields(text), " ")
	if utf8.RuneCountInString(text) > limit {
		text = string([]rune(text)[:limit-1]) + "…"
	}
	return text
}

// Describe turns an event into one readable line without payload content.
func Describe(e state.ChannelEvent) string {
	words := strings.NewReplacer(".", " ", "_", " ").Replace(e.Type)
	line := strings.ToUpper(words[:1]) + words[1:]
	var refs []string
	if e.WorkRef != "" {
		ref := e.WorkRef
		if e.WorkTitle != "" {
			ref += " " + clean(e.WorkTitle, 80)
		}
		refs = append(refs, ref)
	}
	if e.JobRef != "" {
		refs = append(refs, e.JobRef)
	}
	if len(refs) > 0 {
		line += " (" + strings.Join(refs, ", ") + ")"
	}
	if e.Outcome == "failed" {
		line += " — failed"
	}
	return line
}

// Message is the channel-independent text of one delivery.
type Message struct {
	Subject string
	Body    string
}

// Compose builds the text of a delivery for a project. link may be empty.
func Compose(project state.NotificationChannel, events []state.ChannelEvent, link string, test bool) Message {
	title := clean(project.ProjectRef+" "+project.ProjectTitle, 100)
	if test {
		return Message{Subject: "[Rori] Test notification for " + title,
			Body: "This is a test of the channel \"" + clean(project.Name, 80) + "\" for " + title + ".\nIf you can read it, notifications will arrive here.\n"}
	}
	categories := []string{}
	for _, e := range events {
		if e.Category != "" && !contains(categories, e.Category) {
			categories = append(categories, e.Category)
		}
	}
	noun := "events"
	if len(events) == 1 {
		noun = "event"
	}
	subject := fmt.Sprintf("[Rori] %s: %d new %s", title, len(events), noun)
	if len(categories) > 0 {
		subject += " (" + strings.Join(categories, ", ") + ")"
	}
	var body strings.Builder
	body.WriteString(title + "\n\n")
	for _, e := range events {
		fmt.Fprintf(&body, "• %s — %s\n", e.CreatedAt.UTC().Format(time.DateTime), Describe(e))
	}
	if link != "" {
		body.WriteString("\nOpen in Rori: " + link + "\n")
	}
	// A secret that reached an event summary must not reach a mailbox or webhook.
	return Message{Subject: sentinel.RedactSecrets(subject), Body: sentinel.RedactSecrets(body.String())}
}

func contains(values []string, value string) bool {
	for _, v := range values {
		if v == value {
			return true
		}
	}
	return false
}
