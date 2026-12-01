package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/PoQuatre/ft_transcendence/backend/internal/auth"
	"github.com/PoQuatre/ft_transcendence/backend/internal/database"
	"github.com/PoQuatre/ft_transcendence/backend/internal/game/webrtc"
	"github.com/PoQuatre/ft_transcendence/backend/internal/server"
	"github.com/PoQuatre/ft_transcendence/backend/internal/vault"

	"github.com/spf13/cobra"
)

func newServeCmd() *cobra.Command {
	var (
		port       int
		webrtcPort int
		host       string
	)

	cmd := &cobra.Command{
		Use:   "serve",
		Short: "Start the API server",
		RunE: func(cmd *cobra.Command, _ []string) error {
			ctx := cmd.Context()

			external := strings.Split(os.Getenv("EXTERNAL_IP"), ",")
			external = slices.DeleteFunc(external, func(str string) bool { return str == "" })
			webRTC, err := webrtc.New(webrtcPort, external)
			if err != nil {
				return fmt.Errorf("start WebRTC server: %w", err)
			}
			var closeDB func() error
			defer func() {
				closeErr := webRTC.Close()
				if closeErr != nil {
					slog.Error("close WebRTC server", "error", closeErr)
				}
				if closeDB != nil {
					if closeErr = closeDB(); closeErr != nil {
						slog.Error("close database", "error", closeErr)
					}
				}
			}()

			vaultConfig, err := vault.ConfigFromEnv()
			if err != nil {
				return fmt.Errorf("load Vault configuration: %w", err)
			}
			vaultClient, err := vault.Start(ctx, vaultConfig)
			if err != nil {
				return fmt.Errorf("start Vault client: %w", err)
			}

			db, err := database.NewDB(ctx, vaultClient)
			if err != nil {
				return fmt.Errorf("connect database: %w", err)
			}
			closeDB = db.Close

			options := []server.Option{server.WithDatabase(db), server.WithWebRTC(webRTC)}
			if os.Getenv("SMTP_FROM_VAULT") == "true" {
				data, readErr := vaultClient.SMTPConfig(ctx)
				if readErr != nil {
					return readErr
				}
				mailConfig, configErr := auth.MailConfigFromVault(data)
				if configErr != nil {
					return configErr
				}
				options = append(options, server.WithMailConfig(mailConfig))
			}
			srv, err := server.New(options...)
			if err != nil {
				return fmt.Errorf("initialize server: %w", err)
			}

			return serve(ctx, net.JoinHostPort(host, strconv.Itoa(port)),
				srv)
		},
	}

	cmd.Flags().IntVarP(&port, "port", "p", 8080, "port to listen on")
	cmd.Flags().IntVarP(&webrtcPort, "webrtc-port", "P", 9000, "port to listen on")
	cmd.Flags().StringVarP(&host, "host", "H", "0.0.0.0", "host to listen on")

	return cmd
}

func serve(ctx context.Context, addr string, handler http.Handler) error {
	srv := &http.Server{
		Addr:              addr,
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		slog.Info("listening", "addr", srv.Addr)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
			return
		}
		errCh <- nil
	}()

	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()

		//nolint:contextcheck // This is desired otherwise the server would
		//                       shutdown instantly without cleaning up
		if err := srv.Shutdown(shutdownCtx); err != nil {
			return fmt.Errorf("shutdown HTTP server: %w", err)
		}

		if err := <-errCh; !errors.Is(err, http.ErrServerClosed) {
			return err
		}

		return nil
	}
}
