package api

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"inkwell/internal/store"
)

// The contact form on /mitmachen. Messages land in /admin/postfach; admins
// are told by mail that one came in, with only its topic, so the personal
// data stays in one place.

const (
	contactWindow  = time.Hour
	contactPerAddr = 5
	contactOverall = 30

	maxContactName    = 80
	maxContactTeam    = 80
	maxContactEmail   = 254
	minContactMessage = 10
	maxContactMessage = 5000

	// Up to four bytes per rune of the message, and room for the rest.
	contactBodyLimit = utf8.UTFMax*maxContactMessage + 4<<10
)

var contactTopicNames = map[string]string{
	"team":     "Team anmelden / mitmachen",
	"question": "Frage",
	"press":    "Presse",
	"other":    "Sonstiges",
}

type contactRequest struct {
	Topic   string `json:"topic"`
	Name    string `json:"name"`
	Email   string `json:"email"`
	Team    string `json:"team"`
	Message string `json:"message"`
	// The honeypot: hidden in the form, so only bots fill it in.
	Website string `json:"website"`
}

func (req contactRequest) message() (store.ContactMessage, error) {
	m := store.ContactMessage{
		Topic:   req.Topic,
		Name:    oneLine(req.Name),
		Email:   store.NormalizeEmail(req.Email),
		Message: strings.TrimSpace(req.Message),
	}
	if m.Topic == "team" {
		m.Team = oneLine(req.Team)
	}
	switch n := utf8.RuneCountInString(m.Message); {
	case !slices.Contains(store.ContactTopics, m.Topic):
		return m, BadRequest("Bitte wähl aus, worum es geht.").On("topic")
	case m.Name == "":
		return m, BadRequest("Bitte gib deinen Namen ein.").On("name")
	case utf8.RuneCountInString(m.Name) > maxContactName:
		return m, BadRequest(fmt.Sprintf("Der Name darf höchstens %d Zeichen lang sein.", maxContactName)).On("name")
	case !validEmail(m.Email):
		return m, BadRequest("Bitte gib eine E-Mail-Adresse ein, unter der wir dir antworten können.").On("email")
	case utf8.RuneCountInString(m.Team) > maxContactTeam:
		return m, BadRequest(fmt.Sprintf("Der Teamname darf höchstens %d Zeichen lang sein.", maxContactTeam)).On("team")
	case n < minContactMessage:
		return m, BadRequest(fmt.Sprintf("Schreib uns bitte mindestens %d Zeichen.", minContactMessage)).On("message")
	case n > maxContactMessage:
		return m, BadRequest(fmt.Sprintf("Die Nachricht darf höchstens %d Zeichen lang sein.", maxContactMessage)).On("message")
	}
	return m, nil
}

type contactResponse struct {
	OK bool `json:"ok"`
}

// validEmail is the check of an address a public form gives us: it has an
// @, fits the column and has no whitespace. The mail itself is the real test.
func validEmail(email string) bool {
	return strings.Contains(email, "@") && len(email) <= maxContactEmail && !strings.ContainsAny(email, " \t\r\n")
}

func (a *API) contact(w http.ResponseWriter, r *http.Request) error {
	var req contactRequest
	if err := decodeBody(r, &req); err != nil {
		return err
	}
	if req.Website != "" {
		writeJSON(w, contactResponse{true})
		return nil
	}
	m, err := req.message()
	if err != nil {
		return err
	}
	now := a.now()
	if !a.limits.take(now, contactWindow, limitKey{"contact-ip:" + clientIP(r), contactPerAddr}, limitKey{"contact", contactOverall}) {
		return tooMany
	}
	if _, err := a.store.AddContactMessage(r.Context(), m, now); err != nil {
		return err
	}
	if a.mailOn(r.Context()) {
		go a.mailAdmins(ContactMailSubject, ContactMailBody(contactTopicNames[m.Topic], a.publicURL+"/admin/postfach"))
	}
	writeJSON(w, contactResponse{true})
	return nil
}

const ContactMailSubject = "Inkwell: Neue Nachricht im Postfach"

func ContactMailBody(topic, link string) string {
	return fmt.Sprintf(`Hallo,

über das Kontaktformular ist eine neue Nachricht gekommen.

Thema: %s

Lesen und beantworten kannst du sie im Postfach:

%s
`, topic, link)
}

// mailAdmins tells every active admin about something waiting for them.
func (a *API) mailAdmins(subject, body string) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	accounts, err := a.store.Accounts(ctx)
	if err != nil {
		log.Printf("admin mail: %v", err)
		return
	}
	for _, acc := range accounts {
		if !acc.HasRole("admin") || acc.Disabled || acc.PasswordHash == "" {
			continue
		}
		if err := a.mail.Send(ctx, acc.Email, subject, body); err != nil {
			log.Printf("admin mail for account %d: %v", acc.ID, err)
		}
	}
}
