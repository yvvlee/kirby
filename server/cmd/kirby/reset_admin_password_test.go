package main

import (
	"bytes"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/yvvlee/kirby/server/internal/auth/passwordpolicy"
)

func TestRandomAdminPassword(t *testing.T) {
	seen := make(map[string]bool)
	for range 100 {
		value, err := randomAdminPassword()
		require.NoError(t, err)
		require.Len(t, value, 24)
		require.NoError(t, passwordpolicy.Validate(value))
		require.False(t, seen[value])
		seen[value] = true
	}
}

func TestResetAdminPasswordRequiresUsername(t *testing.T) {
	stdout := new(bytes.Buffer)
	command := newRootCommand(stdout, new(bytes.Buffer))
	command.SetArgs([]string{"reset-admin-password"})
	require.EqualError(t, command.Execute(), "administrator username is required")
	require.Empty(t, stdout.String())
}

func TestCreateAdminCommandRemoved(t *testing.T) {
	command := newRootCommand(new(bytes.Buffer), new(bytes.Buffer))
	command.SetArgs([]string{"create-admin"})
	require.ErrorContains(t, command.Execute(), "unknown command")
}
