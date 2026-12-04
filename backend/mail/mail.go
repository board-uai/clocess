// Package mail sends plain-text emails over SMTP (Mailpit in local compose).
package mail

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/smtp"
	"strconv"
	"strings"
	"time"
)

type Mailer interface {
	Send(ctx context.Context, to, subject, body string) error
}

var ErrDisabled = errors.New("mail is not configured (SMTP_HOST is empty)")

// Disabled is used when SMTP_HOST is empty.
type Disabled struct{}

func (Disabled) Send(context.Context, string, string, string) error { return ErrDisabled }

type SMTP struct {
	Host     string
	Port     int
	User     string
	Password string
	From     string
}

// Send uses STARTTLS when the server offers it. Auth is only used when User is set; net/smtp
// refuses PLAIN auth over an unencrypted connection to anything but localhost.
func (m SMTP) Send(_ context.Context, to, subject, body string) error {
	for _, v := range []string{to, subject, m.From} {
		if strings.ContainsAny(v, "\r\n") {
			return errors.New("mail: header value contains a line break")
		}
	}
	var auth smtp.Auth
	if m.User != "" {
		auth = smtp.PlainAuth("", m.User, m.Password, m.Host)
	}
	addr := net.JoinHostPort(m.Host, strconv.Itoa(m.Port))
	return smtp.SendMail(addr, auth, m.From, []string{to}, buildMessage(m.From, to, subject, body))
}

func buildMessage(from, to, subject, body string) []byte {
	var b strings.Builder
	fmt.Fprintf(&b, "From: %s\r\n", from)
	fmt.Fprintf(&b, "To: %s\r\n", to)
	fmt.Fprintf(&b, "Subject: %s\r\n", subject)
	fmt.Fprintf(&b, "Date: %s\r\n", time.Now().UTC().Format(time.RFC1123Z))
	b.WriteString("MIME-Version: 1.0\r\n")
	b.WriteString("Content-Type: text/plain; charset=utf-8\r\n")
	b.WriteString("\r\n")
	b.WriteString(strings.ReplaceAll(body, "\n", "\r\n"))
	b.WriteString("\r\n")
	return []byte(b.String())
}
