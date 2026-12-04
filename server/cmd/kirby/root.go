package kirby

import (
	"fmt"
	"io"
	"os"

	"github.com/spf13/cobra"

	"github.com/yvvlee/kirby/server/internal/version"
)

// Execute runs the Kirby command-line interface.
// Parameters: none; command arguments come from the process.
// Returns: the command failure so main can select a nonzero exit status.
// Throws: argument, configuration, or selected command errors.
func Execute() error {
	return newRootCommand(os.Stdout, os.Stderr).Execute()
}

func newRootCommand(stdout, stderr io.Writer) *cobra.Command {
	command := &cobra.Command{
		Use:           "kirby",
		Short:         "Kirby configuration platform server",
		Long:          "Run the Kirby server and its management commands.",
		Example:       rootExamples(),
		SilenceErrors: true,
		SilenceUsage:  true,
		Version:       version.String(),
	}
	command.SetOut(stdout)
	command.SetErr(stderr)
	command.SetVersionTemplate(fmt.Sprintf("kirby %s\n", version.String()))
	command.AddCommand(newServeCommand())
	command.AddCommand(newResetAdminPasswordCommand())
	command.AddCommand(newHealthcheckCommand())
	command.InitDefaultHelpCmd()
	command.InitDefaultCompletionCmd()

	return command
}

func rootExamples() string {
	return "  KIRBY_CONFIG_PATH=./config.yaml kirby serve\n\n  kirby healthcheck\n\n  KIRBY_CONFIG_PATH=./config.yaml kirby reset-admin-password --username admin"
}
