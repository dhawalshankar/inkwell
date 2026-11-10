// Package mail sends the few emails Inkwell writes (password reset links), by
// SMTP or, for staging and development, into the log.
package mail

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/tls"
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	"mime"
	"mime/quotedprintable"
	"net"
	"net/mail"
	"net/smtp"
	"strconv"
	"strings"
	"time"
)

type Sender interface {
	Send(ctx context.Context, to, subject, body string) error
}

// ErrDisabled is returned by Off: no way to send mail is configured.
var ErrDisabled = errors.New("mail: not configured (no SMTP server set up)")

// Switch is a sender that may be off at the moment, like one whose settings
// an admin changes (internal/settings).
type Switch interface {
	Sender
	On(ctx context.Context) bool
}

// On says whether s would send a mail at all: false for nil and Off.
func On(ctx context.Context, s Sender) bool {
	switch v := s.(type) {
	case nil, Off:
		return false
	case Switch:
		return v.On(ctx)
	}
	return true
}

// Off sends nothing.
type Off struct{}

func (Off) Send(context.Context, string, string, string) error { return ErrDisabled }

// Log writes each mail to the log instead of sending it, for staging (MAIL_LOG=1):
// its links reach only whoever reads the container's log.
type Log struct{}

func (Log) Send(_ context.Context, to, subject, body string) error {
	log.Printf("mail (MAIL_LOG, not sent) to %s: %s\n%s", to, subject, body)
	return nil
}

// SMTP sends through a submission server: implicit TLS on port 465, STARTTLS
// (required, never plaintext) on any other port.
type SMTP struct {
	Host, Port string
	User, Pass string
	From       string // an address, optionally with a name: "Inkwell <liga@example.org>"
}

func (s SMTP) Send(ctx context.Context, to, subject, body string) error {
	from, err := mail.ParseAddress(s.From)
	if err != nil {
		return fmt.Errorf("mail: MAIL_FROM: %w", err)
	}
	rcpt, err := mail.ParseAddress(to)
	if err != nil {
		return fmt.Errorf("mail: recipient: %w", err)
	}
	msg, err := message(from, rcpt, subject, body, time.Now())
	if err != nil {
		return err
	}

	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	addr := net.JoinHostPort(s.Host, s.Port)
	tlsConfig := &tls.Config{ServerName: s.Host, MinVersion: tls.VersionTLS12}
	var conn net.Conn
	if s.Port == "465" {
		conn, err = (&tls.Dialer{Config: tlsConfig}).DialContext(ctx, "tcp", addr)
	} else {
		conn, err = (&net.Dialer{}).DialContext(ctx, "tcp", addr)
	}
	if err != nil {
		return fmt.Errorf("mail: %w", err)
	}
	if deadline, ok := ctx.Deadline(); ok {
		conn.SetDeadline(deadline)
	}
	c, err := smtp.NewClient(conn, s.Host)
	if err != nil {
		conn.Close()
		return fmt.Errorf("mail: %w", err)
	}
	defer c.Close()
	if s.Port != "465" {
		if ok, _ := c.Extension("STARTTLS"); !ok {
			return errors.New("mail: server offers no STARTTLS; refusing to send in plaintext")
		}
		if err := c.StartTLS(tlsConfig); err != nil {
			return fmt.Errorf("mail: STARTTLS: %w", err)
		}
	}
	if s.User != "" {
		if err := c.Auth(smtp.PlainAuth("", s.User, s.Pass, s.Host)); err != nil {
			return fmt.Errorf("mail: auth: %w", err)
		}
	}
	if err := c.Mail(from.Address); err != nil {
		return fmt.Errorf("mail: MAIL FROM: %w", err)
	}
	if err := c.Rcpt(rcpt.Address); err != nil {
		return fmt.Errorf("mail: RCPT TO: %w", err)
	}
	w, err := c.Data()
	if err != nil {
		return fmt.Errorf("mail: DATA: %w", err)
	}
	if _, err := w.Write(msg); err != nil {
		return fmt.Errorf("mail: DATA: %w", err)
	}
	if err := w.Close(); err != nil {
		return fmt.Errorf("mail: DATA: %w", err)
	}
	return c.Quit()
}

// message is a plain-text mail. Addresses come from net/mail and the subject is
// Q-encoded, so no header can be injected through them.
func message(from, to *mail.Address, subject, body string, now time.Time) ([]byte, error) {
	if strings.ContainsAny(subject, "\r\n") {
		return nil, errors.New("mail: subject has a line break")
	}
	id := make([]byte, 12)
	rand.Read(id)
	domain := from.Address[strings.LastIndexByte(from.Address, '@')+1:]
	var b bytes.Buffer
	header := func(k, v string) { b.WriteString(k + ": " + v + "\r\n") }
	header("From", from.String())
	header("To", to.String())
	header("Subject", mime.QEncoding.Encode("utf-8", subject))
	header("Date", now.Format(time.RFC1123Z))
	header("Message-ID", "<"+hex.EncodeToString(id)+"@"+domain+">")
	header("MIME-Version", "1.0")
	header("Content-Type", "text/plain; charset=utf-8")
	header("Content-Transfer-Encoding", "quoted-printable")
	b.WriteString("\r\n")
	qp := quotedprintable.NewWriter(&b)
	if _, err := qp.Write([]byte(strings.ReplaceAll(body, "\n", "\r\n"))); err != nil {
		return nil, err
	}
	if err := qp.Close(); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

// FromEnv picks the sender from SMTP_HOST, SMTP_PORT (default 587), SMTP_USER,
// SMTP_PASS and MAIL_FROM; without SMTP_HOST, Log if MAIL_LOG=1, else Off.
func FromEnv(getenv func(string) string) (Sender, error) {
	host := getenv("SMTP_HOST")
	if host == "" {
		if getenv("MAIL_LOG") == "1" {
			return Log{}, nil
		}
		return Off{}, nil
	}
	s := SMTP{Host: host, Port: getenv("SMTP_PORT"), User: getenv("SMTP_USER"), Pass: getenv("SMTP_PASS"), From: getenv("MAIL_FROM")}
	if s.Port == "" {
		s.Port = "587"
	}
	if _, err := strconv.ParseUint(s.Port, 10, 16); err != nil {
		return nil, fmt.Errorf("SMTP_PORT %q: %w", s.Port, err)
	}
	if _, err := mail.ParseAddress(s.From); err != nil {
		return nil, fmt.Errorf("MAIL_FROM %q: %w", s.From, err)
	}
	return s, nil
}
