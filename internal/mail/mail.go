// Package mail sends the site's email: links to confirm an address, and
// later notices. Mail is queued in the database and sent in the background,
// so that a slow or failing mail server holds up no request and loses no
// message.
package mail

import (
	"context"
	"crypto/rand"
	"crypto/tls"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"mime"
	"net"
	netmail "net/mail"
	"net/smtp"
	"net/url"
	"strings"
	"time"

	"git.cocotask.com/connermo/fansbbs/internal/store"
)

type Message struct {
	To      string
	Subject string
	Body    string // plain text
}

// Sender hands a message to whatever delivers it.
type Sender interface {
	Send(ctx context.Context, m Message) error
}

// Parse reads the FANSBBS_MAIL_URL setting:
//
//	smtp://user:password@host:587   STARTTLS, required unless host is local
//	smtps://user:password@host:465  TLS from the start
//	log:                            write mail to the server log, for development
//
// from is the sender, as in "LinuxFans <noreply@example.com>".
func Parse(rawURL, from string) (Sender, error) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return nil, fmt.Errorf("mail URL: %w", err)
	}
	if u.Scheme == "log" {
		return Log{}, nil
	}
	addr, err := netmail.ParseAddress(from)
	if err != nil {
		return nil, fmt.Errorf("mail sender %q: %w", from, err)
	}
	s := &SMTP{Host: u.Hostname(), Port: u.Port(), From: addr}
	switch u.Scheme {
	case "smtp":
		if s.Port == "" {
			s.Port = "587"
		}
	case "smtps":
		s.ImplicitTLS = true
		if s.Port == "" {
			s.Port = "465"
		}
	default:
		return nil, fmt.Errorf("mail URL scheme must be smtp, smtps or log, got %q", u.Scheme)
	}
	if s.Host == "" {
		return nil, errors.New("mail URL has no host")
	}
	if u.User != nil {
		s.Username = u.User.Username()
		s.Password, _ = u.User.Password()
	}
	return s, nil
}

// Log writes each message to the server log instead of sending it.
type Log struct{}

func (Log) Send(ctx context.Context, m Message) error {
	slog.InfoContext(ctx, "mail", "to", m.To, "subject", m.Subject, "body", m.Body)
	return nil
}

// SMTP sends through a mail server.
type SMTP struct {
	Host, Port         string
	ImplicitTLS        bool
	Username, Password string
	From               *netmail.Address
}

const smtpTimeout = 30 * time.Second

func (s *SMTP) Send(ctx context.Context, m Message) error {
	to, err := netmail.ParseAddress(m.To)
	if err != nil {
		return fmt.Errorf("recipient: %w", err)
	}
	ctx, cancel := context.WithTimeout(ctx, smtpTimeout)
	defer cancel()
	addr := net.JoinHostPort(s.Host, s.Port)
	tlsConfig := &tls.Config{ServerName: s.Host, MinVersion: tls.VersionTLS12}
	var conn net.Conn
	if s.ImplicitTLS {
		conn, err = (&tls.Dialer{Config: tlsConfig}).DialContext(ctx, "tcp", addr)
	} else {
		conn, err = (&net.Dialer{}).DialContext(ctx, "tcp", addr)
	}
	if err != nil {
		return err
	}
	deadline, _ := ctx.Deadline()
	conn.SetDeadline(deadline)
	c, err := smtp.NewClient(conn, s.Host)
	if err != nil {
		conn.Close()
		return err
	}
	defer c.Close()
	if !s.ImplicitTLS {
		if ok, _ := c.Extension("STARTTLS"); ok {
			if err := c.StartTLS(tlsConfig); err != nil {
				return err
			}
		} else if !isLocal(s.Host) {
			return errors.New("mail server does not offer STARTTLS")
		}
	}
	if s.Username != "" {
		// PlainAuth itself refuses to send the password without TLS, except
		// to localhost.
		if err := c.Auth(smtp.PlainAuth("", s.Username, s.Password, s.Host)); err != nil {
			return err
		}
	}
	if err := c.Mail(s.From.Address); err != nil {
		return err
	}
	if err := c.Rcpt(to.Address); err != nil {
		return err
	}
	w, err := c.Data()
	if err != nil {
		return err
	}
	if _, err := w.Write(compose(s.From, to, m, time.Now())); err != nil {
		return err
	}
	if err := w.Close(); err != nil {
		return err
	}
	return c.Quit()
}

func isLocal(host string) bool {
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// compose writes a message as UTF-8 plain text. The body is base64, which
// every mail server passes unchanged whatever the text holds.
func compose(from, to *netmail.Address, m Message, now time.Time) []byte {
	id := make([]byte, 12)
	rand.Read(id)
	domain := from.Address[strings.LastIndexByte(from.Address, '@')+1:]
	var b strings.Builder
	header := func(name, value string) { b.WriteString(name + ": " + value + "\r\n") }
	header("From", from.String())
	header("To", to.String())
	// Each encoded word on a line of its own, so that no line grows long.
	header("Subject", strings.ReplaceAll(mime.BEncoding.Encode("utf-8", m.Subject), "?= =?", "?=\r\n =?"))
	header("Date", now.Format(time.RFC1123Z))
	header("Message-ID", "<"+hex.EncodeToString(id)+"@"+domain+">")
	header("MIME-Version", "1.0")
	header("Content-Type", "text/plain; charset=utf-8")
	header("Content-Transfer-Encoding", "base64")
	b.WriteString("\r\n")
	body := base64.StdEncoding.EncodeToString([]byte(strings.ReplaceAll(m.Body, "\n", "\r\n")))
	for len(body) > 76 {
		b.WriteString(body[:76] + "\r\n")
		body = body[76:]
	}
	b.WriteString(body + "\r\n")
	return []byte(b.String())
}

// Outbox sends queued mail in the background.
type Outbox struct {
	store  *store.Store
	sender Sender
	wake   chan struct{}
}

const (
	pollInterval = 30 * time.Second
	sendLease    = 2 * time.Minute
	// About two days of retries with the backoff below.
	maxAttempts = 12
	// How long sent mail, and mail given up on, stay on record.
	keepSent   = 30 * 24 * time.Hour
	keepFailed = 90 * 24 * time.Hour
	pruneEvery = time.Hour
)

func NewOutbox(st *store.Store, sender Sender) *Outbox {
	return &Outbox{store: st, sender: sender, wake: make(chan struct{}, 1)}
}

// Wake makes the outbox look for mail now, rather than at its next poll.
func (o *Outbox) Wake() {
	select {
	case o.wake <- struct{}{}:
	default:
	}
}

// Run sends mail until ctx ends, and now and then forgets old records.
func (o *Outbox) Run(ctx context.Context) {
	ticker := time.NewTicker(pollInterval)
	defer ticker.Stop()
	pruner := time.NewTicker(pruneEvery)
	defer pruner.Stop()
	for {
		for {
			sent, err := o.sendNext(ctx)
			if err != nil && ctx.Err() == nil {
				slog.ErrorContext(ctx, "mail outbox", "err", err)
			}
			if !sent || err != nil {
				break
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-o.wake:
		case <-ticker.C:
		case <-pruner.C:
			if err := o.store.PruneMail(ctx, keepSent, keepFailed); err != nil && ctx.Err() == nil {
				slog.ErrorContext(ctx, "mail outbox: prune", "err", err)
			}
		}
	}
}

// sendNext sends one due mail. It reports whether there was one.
func (o *Outbox) sendNext(ctx context.Context) (bool, error) {
	m, err := o.store.ClaimMail(ctx, sendLease)
	if err != nil || m == nil {
		return false, err
	}
	err = o.sender.Send(ctx, Message{To: m.To, Subject: m.Subject, Body: m.Body})
	if err == nil {
		return true, o.store.MailSent(ctx, m.ID)
	}
	if ctx.Err() != nil {
		return true, ctx.Err()
	}
	giveUp := m.Attempts+1 >= maxAttempts
	slog.WarnContext(ctx, "mail not sent", "to", m.To, "attempt", m.Attempts+1, "giving_up", giveUp, "err", err)
	return true, o.store.MailFailed(ctx, m.ID, err.Error(), backoff(m.Attempts), giveUp)
}

// backoff is the wait after the given number of earlier failures: a minute,
// doubling up to six hours.
func backoff(attempts int) time.Duration {
	d := time.Minute << min(attempts, 9)
	return min(d, 6*time.Hour)
}
