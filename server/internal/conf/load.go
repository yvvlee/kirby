package conf

import (
	"errors"
	"os"
	"path/filepath"
	"strings"

	"github.com/go-kratos/kratos/v3/config"
	"github.com/go-kratos/kratos/v3/config/env"
	"github.com/go-kratos/kratos/v3/config/file"
)

const ConfigPathEnvironment = "KIRBY_CONFIG_PATH"

// NewConfig loads the configuration file specified by KIRBY_CONFIG_PATH.
func NewConfig() (*Config, func(), error) {
	configPath := os.Getenv(ConfigPathEnvironment)
	if strings.TrimSpace(configPath) == "" {
		return nil, nil, errors.New("configuration file required: set KIRBY_CONFIG_PATH")
	}
	return LoadFile(configPath)
}

// LoadFile loads, scans, and validates configuration from the given file path.
func LoadFile(configPath string) (*Config, func(), error) {
	c := config.New(
		config.WithSource(
			env.NewSource("KIRBY_"),
			file.NewSource(filepath.Clean(configPath)),
		),
	)
	var err error

	if err = c.Load(); err != nil {
		return nil, nil, err
	}
	cleanup := func() {
		_ = c.Close()
	}
	defer func() {
		if err != nil {
			cleanup()
		}
	}()

	var bc Config
	if err = scanConfig(c, &bc); err != nil {
		return nil, nil, err
	}
	if err = bc.Validate(); err != nil {
		return nil, nil, err
	}

	return &bc, cleanup, nil
}
