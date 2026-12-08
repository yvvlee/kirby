package main

import (
	"fmt"
	"io"

	"github.com/spf13/cobra"
)

func newRootCommand(stdout, stderr io.Writer) *cobra.Command {
	command := &cobra.Command{
		Use:           "kirby",
		Short:         "Kirby configuration platform server",
		Long:          "Run the Kirby server and its management commands.",
		Example:       rootExamples(),
		SilenceErrors: true,
		SilenceUsage:  true,
		Version:       versionString(),
	}
	command.SetOut(stdout)
	command.SetErr(stderr)
	command.SetVersionTemplate(fmt.Sprintf("kirby %s\n", versionString()))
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
