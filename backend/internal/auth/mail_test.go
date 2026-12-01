package auth

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/labstack/echo/v5"
)

func TestMailConfigFromVault(t *testing.T) {
	valid := map[string]any{"host": "smtp.example.org", "port": "587", "sender": "sender@example.org", "security": "starttls", "username": "user", "password": "secret"}
	for _, tc := range []struct {
		name    string
		change  func(map[string]any)
		wantErr bool
	}{
		{"authenticated", func(map[string]any) {}, false},
		{"mailpit", func(m map[string]any) { m["security"], m["username"], m["password"] = "none", "", "" }, false},
		{"implicit tls", func(m map[string]any) { m["security"] = "tls" }, false},
		{"partial credentials", func(m map[string]any) { m["password"] = "" }, true},
		{"plaintext credentials", func(m map[string]any) { m["security"] = "none" }, true},
		{"invalid port", func(m map[string]any) { m["port"] = "65536" }, true},
		{"invalid sender", func(m map[string]any) { m["sender"] = "not an address" }, true},
		{"invalid security", func(m map[string]any) { m["security"] = "optional" }, true},
		{"invalid credential type", func(m map[string]any) { m["username"], m["password"] = 1, 2 }, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data := make(map[string]any)
			for key, value := range valid {
				data[key] = value
			}
			tc.change(data)
			_, err := MailConfigFromVault(data)
			if (err != nil) != tc.wantErr {
				t.Fatalf("error = %v", err)
			}
		})
	}
	cfg, err := MailConfigFromVault(nil)
	if cfg != nil || err != nil {
		t.Fatalf("missing config = %v, %v", cfg, err)
	}
}

func TestSendMailToUnauthenticatedSMTP(t *testing.T) {
	listener, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := listener.Close(); err != nil {
			t.Error(err)
		}
	}()
	messages := make(chan string, 1)
	go func() {
		conn, acceptErr := listener.Accept()
		if acceptErr != nil {
			messages <- ""
			return
		}
		var message strings.Builder
		defer func() {
			if err := conn.Close(); err != nil {
				t.Error(err)
			}
			messages <- message.String()
		}()
		write := func(response string) bool {
			_, err := fmt.Fprint(conn, response)
			return err == nil
		}
		if !write("220 localhost ESMTP\r\n") {
			return
		}
		scanner := bufio.NewScanner(conn)
		inData := false
		for scanner.Scan() {
			line := scanner.Text()
			switch {
			case inData && line == ".":
				inData = false
				if !write("250 accepted\r\n") {
					return
				}
			case inData:
				message.WriteString(line + "\n")
			case strings.HasPrefix(line, "EHLO"):
				if !write("250 localhost\r\n") {
					return
				}
			case strings.HasPrefix(line, "DATA"):
				inData = true
				if !write("354 send data\r\n") {
					return
				}
			case strings.HasPrefix(line, "QUIT"):
				write("221 bye\r\n")
				return
			default:
				if !write("250 ok\r\n") {
					return
				}
			}
		}
	}()
	s := NewService(nil)
	addr, ok := listener.Addr().(*net.TCPAddr)
	if !ok {
		t.Fatal("listener is not TCP")
	}
	s.SetMailConfig(&MailConfig{Host: "127.0.0.1", Port: addr.Port, Security: "none", Sender: "sender@example.org"})
	if err := s.sendMail(context.Background(), "recipient@example.org", "test subject", "hello"); err != nil {
		t.Fatal(err)
	}
	message := <-messages
	if !strings.Contains(message, "sender@example.org") || !strings.Contains(message, "recipient@example.org") || !strings.Contains(message, "test subject") {
		t.Fatalf("unexpected message: %s", message)
	}
}

func TestDisabledMailOperations(t *testing.T) {
	repo := newMockRepository()
	s := NewService(repo)
	s.SetMailConfig(nil)
	ctx := context.Background()
	id := uuid.New()
	for name, operation := range map[string]func() error{
		"forgot password": func() error { return s.SendForgotPasswordMail(ctx, &User{}) },
		"email 2fa":       func() error { return s.SetEmail2FA(ctx, id, true, "password") },
		"reset password":  func() error { return s.ResetPasswordWithToken(ctx, "token", "password") },
	} {
		t.Run(name, func(t *testing.T) {
			var httpErr *echo.HTTPError
			if err := operation(); !errors.As(err, &httpErr) || httpErr.Code != http.StatusServiceUnavailable {
				t.Fatalf("error = %v", err)
			}
		})
	}
	user := &User{ID: id, Email: "old@example.org"}
	repo.users[user.Email] = user
	if err := s.SendVerificationEmail(ctx, id, user.Email); err != nil || !user.Verified {
		t.Fatalf("verification: verified = %v, error = %v", user.Verified, err)
	}
	if err := s.RequestMailChange(ctx, id, "user@example.org"); err != nil || !user.Verified || user.Email != "user@example.org" {
		t.Fatalf("email change: user = %+v, error = %v", user, err)
	}
	created, err := s.SignUp(ctx, SignupRequest{Username: "newuser", Email: "new@example.org", Password: "password"})
	if err != nil || !created.Verified {
		t.Fatalf("signup: user = %+v, error = %v", created, err)
	}
	if len(repo.passwordresettokens) != 0 || len(repo.usersverifs) != 0 || len(repo.newmailverifs) != 0 {
		t.Fatal("disabled email created tokens")
	}
	if err := s.SendExportMail(ctx, &User{}); err != nil {
		t.Fatal(err)
	}
	if err := s.SendDeleteMail(ctx, &User{}); err != nil {
		t.Fatal(err)
	}
}
