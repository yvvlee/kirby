package main

import (
	"context"
	"crypto/rand"
	"fmt"
	"io"
	"log/slog"
	"strings"

	"github.com/spf13/cobra"

	"github.com/yvvlee/kirby/server/internal/auth/password"
	"github.com/yvvlee/kirby/server/internal/auth/passwordpolicy"
	"github.com/yvvlee/kirby/server/internal/logic"
)

func newResetAdminPasswordCommand() *cobra.Command {
	var username string
	command := &cobra.Command{
		Use:   "reset-admin-password",
		Short: "Reset an existing system administrator's password",
		Long:  "Generate a random password for an existing system administrator and print it after saving successfully.",
		Args:  cobra.NoArgs,
		RunE: func(command *cobra.Command, _ []string) error {
			if strings.TrimSpace(username) == "" {
				return fmt.Errorf("administrator username is required")
			}
			return runResetAdminPassword(command.Context(), command.OutOrStdout(), strings.ToLower(strings.TrimSpace(username)))
		},
	}
	command.Flags().StringVar(&username, "username", "", "existing system administrator username")
	return command
}

const maxRandomPasswordAttempts = 128

func randomAdminPassword() (string, error) {
	for range maxRandomPasswordAttempts {
		value := rand.Text()[:24]
		if passwordpolicy.Validate(value) == nil {
			return value, nil
		}
	}
	return "", fmt.Errorf("generate random password satisfying password policy")
}

type adminPasswordReset struct {
	Accounts *logic.AccountChanges
	Hasher   password.Hasher
	Logger   *slog.Logger
}

func runResetAdminPassword(ctx context.Context, stdout io.Writer, username string) error {
	dependencies, cleanup, err := wireAdminPasswordReset(ctx)
	if err != nil {
		return fmt.Errorf("initialize administrator password reset: %w", err)
	}
	defer cleanup()
	plain, err := dependencies.reset(ctx, username)
	if err != nil {
		return fmt.Errorf("reset administrator password: %w", err)
	}
	dependencies.Logger.InfoContext(ctx, "System administrator password reset", "username", username)
	_, err = fmt.Fprintf(stdout, "System administrator password reset for %s: %s\n", username, plain)
	return err
}

func (r *adminPasswordReset) reset(ctx context.Context, username string) (string, error) {
	plain, err := randomAdminPassword()
	if err != nil {
		return "", err
	}
	hash, err := r.Hasher.Hash(plain)
	if err != nil {
		return "", err
	}
	if err := r.Accounts.ResetSystemAdminPassword(ctx, username, hash); err != nil {
		return "", err
	}
	return plain, nil
}
