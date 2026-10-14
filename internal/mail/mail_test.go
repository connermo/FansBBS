package mail

import (
	"encoding/base64"
	"io"
	"mime"
	netmail "net/mail"
	"strings"
	"testing"
	"time"
)

func TestParse(t *testing.T) {
	const from = "LinuxFans <noreply@example.com>"
	cases := []struct {
		url              string
		host, port, user string
		implicitTLS      bool
	}{
		{"smtp://mailer:secret@smtp.example.com", "smtp.example.com", "587", "mailer", false},
		{"smtp://smtp.example.com:2525", "smtp.example.com", "2525", "", false},
		{"smtps://mailer:p%40ss@smtp.example.com", "smtp.example.com", "465", "mailer", true},
	}
	for _, c := range cases {
		sender, err := Parse(c.url, from)
		if err != nil {
			t.Fatalf("%s: %v", c.url, err)
		}
		s := sender.(*SMTP)
		if s.Host != c.host || s.Port != c.port || s.Username != c.user || s.ImplicitTLS != c.implicitTLS {
			t.Errorf("%s: got %+v", c.url, s)
		}
		if s.From.Address != "noreply@example.com" {
			t.Errorf("%s: from %v", c.url, s.From)
		}
	}
	if s, _ := Parse("smtps://mailer:p%40ss@smtp.example.com", from); s.(*SMTP).Password != "p@ss" {
		t.Errorf("escaped password: %q", s.(*SMTP).Password)
	}
	if s, err := Parse("log:", ""); err != nil || s != (Log{}) {
		t.Errorf("log: %v, %v", s, err)
	}
	for _, bad := range []string{"http://smtp.example.com", "smtp://", "smtp://:587"} {
		if _, err := Parse(bad, from); err == nil {
			t.Errorf("%s: no error", bad)
		}
	}
	if _, err := Parse("smtp://smtp.example.com", "not an address"); err == nil {
		t.Error("bad sender: no error")
	}
}

func TestCompose(t *testing.T) {
	from := &netmail.Address{Name: "LinuxFans", Address: "noreply@example.com"}
	to := &netmail.Address{Address: "alice@example.com"}
	body := "爱丽丝，你好：\n\n" + strings.Repeat("很长的一行。", 30) + "\n"
	raw := compose(from, to, Message{Subject: "验证你在 LinuxFans 的邮箱", Body: body}, time.Date(2026, 10, 14, 9, 0, 0, 0, time.UTC))

	for _, line := range strings.Split(string(raw), "\r\n") {
		if len(line) > 78 {
			t.Errorf("line of %d bytes: %q", len(line), line)
		}
	}
	msg, err := netmail.ReadMessage(strings.NewReader(string(raw)))
	if err != nil {
		t.Fatal(err)
	}
	subject, err := new(mime.WordDecoder).DecodeHeader(msg.Header.Get("Subject"))
	if err != nil || subject != "验证你在 LinuxFans 的邮箱" {
		t.Errorf("subject %q, %v", subject, err)
	}
	if got := msg.Header.Get("From"); got != `"LinuxFans" <noreply@example.com>` {
		t.Errorf("from %q", got)
	}
	if !strings.HasSuffix(msg.Header.Get("Message-ID"), "@example.com>") {
		t.Errorf("message id %q", msg.Header.Get("Message-ID"))
	}
	encoded, _ := io.ReadAll(msg.Body)
	decoded, err := base64.StdEncoding.DecodeString(strings.ReplaceAll(string(encoded), "\r\n", ""))
	if err != nil {
		t.Fatal(err)
	}
	if string(decoded) != strings.ReplaceAll(body, "\n", "\r\n") {
		t.Errorf("body %q", decoded)
	}
}

func TestBackoff(t *testing.T) {
	want := []time.Duration{time.Minute, 2 * time.Minute, 4 * time.Minute}
	for i, w := range want {
		if got := backoff(i); got != w {
			t.Errorf("backoff(%d) = %v, want %v", i, got, w)
		}
	}
	if got := backoff(maxAttempts); got != 6*time.Hour {
		t.Errorf("backoff(%d) = %v, want the 6h cap", maxAttempts, got)
	}
}
