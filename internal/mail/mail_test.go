package mail

import (
	"net/mail"
	"strings"
	"testing"
	"time"
)

func TestMessage(t *testing.T) {
	from, _ := mail.ParseAddress("Inkwell <liga@example.org>")
	to, _ := mail.ParseAddress("kim@example.org")
	msg, err := message(from, to, "Passwort zurücksetzen", "Hallo Kim,\nhier ist der Link.\n", time.Date(2026, 11, 6, 12, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	s := string(msg)
	for _, want := range []string{
		"From: \"Inkwell\" <liga@example.org>\r\n",
		"To: <kim@example.org>\r\n",
		"Subject: =?utf-8?q?Passwort_zur=C3=BCcksetzen?=\r\n",
		"@example.org>\r\n",
		"\r\n\r\nHallo Kim,\r\nhier ist der Link.\r\n",
	} {
		if !strings.Contains(s, want) {
			t.Errorf("message lacks %q:\n%s", want, s)
		}
	}
	if _, err := message(from, to, "x\r\nBcc: a@example.org", "", time.Now()); err == nil {
		t.Error("subject with a line break accepted")
	}
}

func TestFromEnv(t *testing.T) {
	env := func(m map[string]string) func(string) string { return func(k string) string { return m[k] } }
	if s, _ := FromEnv(env(nil)); s != (Off{}) {
		t.Errorf("no env = %T", s)
	}
	if s, _ := FromEnv(env(map[string]string{"MAIL_LOG": "1"})); s != (Log{}) {
		t.Errorf("MAIL_LOG = %T", s)
	}
	s, err := FromEnv(env(map[string]string{"SMTP_HOST": "smtp.example.org", "MAIL_FROM": "liga@example.org"}))
	if err != nil || s.(SMTP).Port != "587" {
		t.Errorf("SMTP = %+v, %v", s, err)
	}
	if _, err := FromEnv(env(map[string]string{"SMTP_HOST": "smtp.example.org"})); err == nil {
		t.Error("SMTP without MAIL_FROM accepted")
	}
}
