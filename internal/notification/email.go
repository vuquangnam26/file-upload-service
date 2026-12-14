package notification

import (
	"context"
	"fmt"
	"net"
	"net/smtp"
	"strings"
)

// EmailConfig configures the SMTP EmailNotifier.
type EmailConfig struct {
	Host      string
	Port      string
	Username  string
	Password  string
	From      string
	DefaultTo string
	// OnlyEvents restricts which message.Type values trigger an email.
	// If empty, all notification types send an email.
	OnlyEvents map[string]bool
}

type emailNotifier struct {
	cfg EmailConfig
}

// NewEmailNotifier creates a Notifier that sends emails via SMTP (e.g. MailHog locally).
func NewEmailNotifier(cfg EmailConfig) Notifier {
	if cfg.From == "" {
		cfg.From = "noreply@file-upload.local"
	}
	if cfg.OnlyEvents == nil {
		// By default, email only on scan completion to avoid spamming one email per worker.
		cfg.OnlyEvents = map[string]bool{
			"file.scanned": true,
		}
	}
	return &emailNotifier{cfg: cfg}
}

func (e *emailNotifier) Notify(ctx context.Context, recipient string, msg Message) error {
	if len(e.cfg.OnlyEvents) > 0 && !e.cfg.OnlyEvents[msg.Type] {
		return nil
	}

	to := strings.TrimSpace(recipient)
	if !strings.Contains(to, "@") {
		to = e.cfg.DefaultTo
	}
	if to == "" {
		return nil
	}

	subject := fmt.Sprintf("[File Upload Service] %s", msg.Type)
	if msg.FileName != "" {
		subject = fmt.Sprintf("[File Upload Service] %s - %s", msg.Type, msg.FileName)
	}

	body := buildEmailBody(e.cfg.From, to, subject, msg)
	addr := net.JoinHostPort(e.cfg.Host, e.cfg.Port)

	var auth smtp.Auth
	if e.cfg.Username != "" {
		auth = smtp.PlainAuth("", e.cfg.Username, e.cfg.Password, e.cfg.Host)
	}

	// Run SendMail in a goroutine so context cancellation is respected.
	errCh := make(chan error, 1)
	go func() {
		errCh <- smtp.SendMail(addr, auth, e.cfg.From, []string{to}, []byte(body))
	}()

	select {
	case <-ctx.Done():
		return fmt.Errorf("email.Notify: %w", ctx.Err())
	case err := <-errCh:
		if err != nil {
			return fmt.Errorf("email.Notify: send to %s via %s: %w", to, addr, err)
		}
		return nil
	}
}

func buildEmailBody(from, to, subject string, msg Message) string {
	var b strings.Builder
	b.WriteString(fmt.Sprintf("From: %s\r\n", from))
	b.WriteString(fmt.Sprintf("To: %s\r\n", to))
	b.WriteString(fmt.Sprintf("Subject: %s\r\n", subject))
	b.WriteString("MIME-Version: 1.0\r\n")
	b.WriteString("Content-Type: text/plain; charset=UTF-8\r\n")
	b.WriteString("\r\n")
	b.WriteString(fmt.Sprintf("Event: %s\r\n", msg.Type))
	b.WriteString(fmt.Sprintf("File ID: %s\r\n", msg.FileID.String()))
	if msg.FileName != "" {
		b.WriteString(fmt.Sprintf("File Name: %s\r\n", msg.FileName))
	}
	if msg.Status != "" {
		b.WriteString(fmt.Sprintf("Status: %s\r\n", msg.Status))
	}
	b.WriteString(fmt.Sprintf("Summary: %s\r\n", msg.Summary))
	b.WriteString(fmt.Sprintf("Timestamp: %s\r\n", msg.Timestamp.Format("2006-01-02T15:04:05Z07:00")))
	return b.String()
}
