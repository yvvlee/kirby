package main

import (
	"context"
	"crypto/rand"
	"fmt"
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
		Long:  "Generate a random password for an existing system administrator and log it after saving successfully.",
		Args:  cobra.NoArgs,
		RunE: func(command *cobra.Command, _ []string) error {
			if strings.TrimSpace(username) == "" {
				return fmt.Errorf("administrator username is required")
			}
			return runResetAdminPassword(command.Context(), strings.ToLower(strings.TrimSpace(username)))
		},
	}
	command.Flags().StringVar(&username, "username", "", "existing system administrator username")
	return command
}

func randomAdminPassword() string {
	for {
		value := rand.Text()[:24]
		if passwordpolicy.Validate(value) == nil {
			return value
		}
	}
}

type adminPasswordReset struct {
	Accounts *logic.AccountChanges
	Hasher   password.Hasher
	Logger   *slog.Logger
}

func runResetAdminPassword(ctx context.Context, username string) error {
	dependencies, cleanup, err := wireAdminPasswordReset(ctx)
	if err != nil {
		return fmt.Errorf("initialize administrator password reset: %w", err)
	}
	defer cleanup()
	plain, err := dependencies.reset(ctx, username)
	if err != nil {
		return fmt.Errorf("reset administrator password: %w", err)
	}
	dependencies.Logger.InfoContext(ctx, "System administrator password reset", "username", username, "password", plain)
	return nil
}

func (r *adminPasswordReset) reset(ctx context.Context, username string) (string, error) {
	plain := randomAdminPassword()
	hash, err := r.Hasher.Hash(plain)
	if err != nil {
		return "", err
	}
	if err := r.Accounts.ResetSystemAdminPassword(ctx, username, hash); err != nil {
		return "", err
	}
	return plain, nil
}
