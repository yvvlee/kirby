package kirby

import (
	"bytes"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestVersionFlag(t *testing.T) {
	stdout := new(bytes.Buffer)
	command := newRootCommand(stdout, new(bytes.Buffer))
	command.SetArgs([]string{"--version"})

	require.NoError(t, command.Execute())
	require.True(t, strings.HasPrefix(stdout.String(), "kirby "))
}

func TestServeUsesConfigFlag(t *testing.T) {
	stdout := new(bytes.Buffer)
	command := newRootCommand(stdout, new(bytes.Buffer))
	command.SetArgs([]string{"serve", "--help"})
	require.NoError(t, command.Execute())
	require.Contains(t, stdout.String(), "KIRBY_CONFIG_PATH")
	require.Contains(t, stdout.String(), "--web-root")
	require.NotContains(t, stdout.String(), "--http-address")
}

func TestCLIHelpAlwaysUsesEnglish(t *testing.T) {
	for _, language := range []string{"zh_CN.UTF-8", "en_US.UTF-8", "C.UTF-8"} {
		t.Run(language, func(t *testing.T) {
			t.Setenv("LANG", language)
			for _, args := range [][]string{{"--help"}, {"serve", "--help"}, {"reset-admin-password", "--help"}, {"healthcheck", "--help"}, {"completion", "bash", "--help"}} {
				stdout := new(bytes.Buffer)
				command := newRootCommand(stdout, new(bytes.Buffer))
				command.SetArgs(args)
				require.NoError(t, command.Execute())
				require.Contains(t, stdout.String(), "Usage:")
				require.NotRegexp(t, `[\p{Han}]`, stdout.String())
			}
		})
	}
}

func TestHelpSubcommandShowsRequestedTarget(t *testing.T) {
	tests := []struct {
		name     string
		language string
		target   string
		want     string
	}{
		{
			name:     "serve Chinese",
			language: "zh_CN.UTF-8",
			target:   "serve",
			want:     "Start Kirby and serve the browser application.",
		},
		{
			name:     "create admin Chinese",
			language: "zh_CN.UTF-8",
			target:   "reset-admin-password",
			want:     "Generate a random password for an existing system administrator",
		},
		{
			name:     "serve English",
			language: "en_US.UTF-8",
			target:   "serve",
			want:     "Start Kirby and serve the browser application.",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Setenv("LANG", test.language)
			stdout := new(bytes.Buffer)
			command := newRootCommand(stdout, new(bytes.Buffer))
			command.SetArgs([]string{"help", test.target})
			require.NoError(t, command.Execute())
			require.Contains(t, stdout.String(), test.want)
		})
	}
}

func TestHelpSubcommandUnknownTargetKeepsUsageBehavior(t *testing.T) {
	t.Setenv("LANG", "zh_CN.UTF-8")
	stdout := new(bytes.Buffer)
	command := newRootCommand(stdout, new(bytes.Buffer))
	command.SetArgs([]string{"help", "missing-command"})
	require.NoError(t, command.Execute())
	require.Contains(t, stdout.String(), "Unknown help topic")
	require.Contains(t, stdout.String(), "missing-command")
	require.Contains(t, stdout.String(), "Available Commands:")
}

func TestCompletionHelpUsesEnglish(t *testing.T) {
	t.Setenv("LANG", "zh_CN.UTF-8")
	stdout := new(bytes.Buffer)
	command := newRootCommand(stdout, new(bytes.Buffer))
	command.SetArgs([]string{"completion", "bash", "--help"})
	require.NoError(t, command.Execute())
	require.Contains(t, stdout.String(), "Generate the autocompletion script for the bash shell")
	require.Contains(t, stdout.String(), "disable completion descriptions")
}

func TestConfigurationFlagRemoved(t *testing.T) {
	for _, name := range []string{"serve", "reset-admin-password"} {
		command := newRootCommand(new(bytes.Buffer), new(bytes.Buffer))
		command.SetArgs([]string{name, "--config", "./config.yaml"})
		require.ErrorContains(t, command.Execute(), "unknown flag: --config")
	}
}
