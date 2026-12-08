package main

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestVersionString(t *testing.T) {
	require.Equal(t, "dev (commit=unknown, built=unknown)", versionString())
}
