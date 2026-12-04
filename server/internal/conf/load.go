package conf

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/go-kratos/kratos/v2/config"
	"github.com/go-kratos/kratos/v2/config/env"
	"github.com/go-kratos/kratos/v2/config/file"
)

const ConfigPathEnvironment = "KIRBY_CONFIG_PATH"

// NewConfig loads the explicitly selected local configuration file.
//
// Parameters: none. The configuration path comes from KIRBY_CONFIG_PATH.
// Returns: 解析并校验后的全局配置，以及用于关闭配置源的 cleanup 函数。
// Throws: 配置源创建、加载、解析或校验失败时返回错误。
func NewConfig() (*Config, func(), error) {
	configPath := os.Getenv(ConfigPathEnvironment)
	if strings.TrimSpace(configPath) == "" {
		return nil, nil, errors.New("configuration file required: set KIRBY_CONFIG_PATH")
	}
	fmt.Printf("Loading config file: %s\n", configPath)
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
		if closeErr := c.Close(); closeErr != nil {
			fmt.Printf("config cleanup error: %+v", closeErr)
		}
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
