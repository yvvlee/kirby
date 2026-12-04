package kirby

import (
	"context"
	"fmt"

	"github.com/spf13/cobra"

	serverruntime "github.com/yvvlee/kirby/server/internal/server"
)

func newServeCommand() *cobra.Command {
	var webRoot string

	command := &cobra.Command{
		Use:     "serve",
		Short:   "Start the Kirby server",
		Long:    "Start Kirby and serve the browser application.",
		Example: "  KIRBY_CONFIG_PATH=./config.yaml kirby serve --web-root ./web/dist",
		RunE: func(command *cobra.Command, _ []string) error {
			return runServer(command.Context(), webRoot)
		},
	}
	command.Flags().StringVar(&webRoot, "web-root", "", "path to the built web application")

	return command
}

func runServer(ctx context.Context, webRoot string) error {
	webHandler, err := serverruntime.NewWebHandler(webRoot)
	if err != nil {
		return fmt.Errorf("load web application: %w", err)
	}
	app, cleanup, err := wireServer(ctx, webHandler)
	if err != nil {
		return fmt.Errorf("initialize server: %w", err)
	}
	defer cleanup()
	if err := app.Run(); err != nil {
		return fmt.Errorf("run server: %w", err)
	}

	return nil
}
