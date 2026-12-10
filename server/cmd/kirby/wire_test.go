package main

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestInitializeMissingConfigSourceFails(t *testing.T) {
	t.Setenv("KIRBY_CONFIG_PATH", "")
	_, _, err := wireServer(context.Background(), "", "dev")
	require.EqualError(t, err, "configuration file required: set KIRBY_CONFIG_PATH")
}

func TestInitializeInvalidConfigFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "kirby.yaml")
	require.NoError(t, os.WriteFile(path, []byte("database: bogus\n"), 0o600))
	t.Setenv("KIRBY_CONFIG_PATH", path)
	_, _, err := wireServer(context.Background(), "", "dev")
	require.Error(t, err)
}

func TestAdminPasswordResetMissingConfigSourceFails(t *testing.T) {
	t.Setenv("KIRBY_CONFIG_PATH", "")
	err := runResetAdminPassword(context.Background(), io.Discard, "admin")
	require.EqualError(t, err, "initialize administrator password reset: configuration file required: set KIRBY_CONFIG_PATH")
}
