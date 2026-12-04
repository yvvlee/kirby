package kirby

import (
	"context"
	"crypto/rand"
	"fmt"
	"io"
	"strings"

	"github.com/spf13/cobra"

	"github.com/yvvlee/kirby/server/internal/auth/password"
	"github.com/yvvlee/kirby/server/internal/auth/passwordpolicy"
	"github.com/yvvlee/kirby/server/internal/conf"
	"github.com/yvvlee/kirby/server/internal/infra"
	"github.com/yvvlee/kirby/server/internal/logic"
	"github.com/yvvlee/kirby/server/internal/repository"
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
			return runResetAdminPassword(command.Context(), command.OutOrStdout(), command.ErrOrStderr(), strings.ToLower(strings.TrimSpace(username)))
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

func runResetAdminPassword(ctx context.Context, stdout, stderr io.Writer, username string) error {
	cfg, cleanup, err := conf.NewConfig()
	if err != nil {
		return err
	}
	defer cleanup()
	store, closeStore, err := openAdminStorage(ctx, cfg, stderr)
	if err != nil {
		return err
	}
	defer closeStore()
	plain := randomAdminPassword()
	hash, err := password.NewDefault().Hash(plain)
	if err != nil {
		return err
	}
	users := logic.NewAccountChanges(repository.NewUserRepository(store), repository.NewRefreshTokenRepository(store))
	err = store.CoreDB.TX(ctx, func(txctx context.Context) error {
		return users.ResetSystemAdminPassword(txctx, username, hash)
	})
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(stdout, "Password reset for system administrator %q.\nPassword: %s\n", username, plain)
	return err
}

func openAdminStorage(ctx context.Context, cfg *conf.Config, stderr io.Writer) (*infra.Storage, func(), error) {
	logger, err := infra.NewLoggerWithWriter(stderr, cfg.Log)
	if err != nil {
		return nil, nil, err
	}
	engine, cleanupEngine, err := infra.NewCoreEngine(ctx, cfg, infra.NewDBLogger(logger))
	if err != nil {
		_ = logger.Close()
		return nil, nil, err
	}
	return &infra.Storage{CoreDB: engine}, func() {
		cleanupEngine()
		if err := logger.Close(); err != nil {
			_, _ = fmt.Fprintf(stderr, "close logger: %v\n", err)
		}
	}, nil
}
