package auth

import (
	"context"
	"errors"
	"fmt"
	"net/mail"
	"strconv"

	gomail "github.com/wneessen/go-mail"
)

type MailConfig struct {
	Host     string
	Sender   string
	Security string
	Username string
	Password string
	Port     int
}

func MailConfigFromVault(data map[string]any) (*MailConfig, error) {
	if data == nil {
		return nil, nil //nolint:nilnil // Missing SMTP configuration means email is disabled.
	}
	get := func(key string) string {
		value, ok := data[key].(string)
		if !ok {
			return ""
		}
		return value
	}
	for _, key := range []string{"host", "port", "sender", "security", "username", "password"} {
		if value, ok := data[key]; ok {
			if _, ok := value.(string); !ok {
				return nil, errors.New("invalid SMTP configuration in Vault")
			}
		}
	}
	port, err := strconv.Atoi(get("port"))
	cfg := &MailConfig{
		Host:     get("host"),
		Port:     port,
		Sender:   get("sender"),
		Security: get("security"),
		Username: get("username"),
		Password: get("password"),
	}
	_, addressErr := mail.ParseAddress(cfg.Sender)
	if err != nil || port < 1 || port > 65535 || cfg.Host == "" || addressErr != nil ||
		(cfg.Security != "none" && cfg.Security != "starttls" && cfg.Security != "tls") ||
		(cfg.Username == "") != (cfg.Password == "") || (cfg.Security == "none" && cfg.Username != "") {
		return nil, errors.New("invalid SMTP configuration in Vault")
	}
	return cfg, nil
}

func (s *Service) sendMail(ctx context.Context, to, subj, body string) error {
	if s.mail == nil {
		return mailDisabled()
	}
	m := gomail.NewMsg()
	if err := m.From(s.mail.Sender); err != nil {
		return fmt.Errorf("error 'From': %w", err)
	}
	if err := m.To(to); err != nil {
		return fmt.Errorf("error 'To': %w", err)
	}
	m.Subject(subj)
	m.SetBodyString(gomail.TypeTextHTML, body)

	opts := []gomail.Option{gomail.WithPort(s.mail.Port)}
	switch s.mail.Security {
	case "none":
		opts = append(opts, gomail.WithTLSPolicy(gomail.NoTLS))
	case "starttls":
		opts = append(opts, gomail.WithTLSPolicy(gomail.TLSMandatory))
	case "tls":
		opts = append(opts, gomail.WithSSL())
	}
	if s.mail.Username != "" {
		opts = append(opts, gomail.WithSMTPAuth(gomail.SMTPAuthPlain), gomail.WithUsername(s.mail.Username), gomail.WithPassword(s.mail.Password))
	}
	c, err := gomail.NewClient(s.mail.Host, opts...)
	if err != nil {
		return fmt.Errorf("error 'NewClient': %w", err)
	}
	if err := c.DialAndSendWithContext(ctx, m); err != nil {
		return fmt.Errorf("failed to send: %w", err)
	}
	return nil
}
