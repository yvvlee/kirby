package infra

import (
	"fmt"
	"io"
	"log/slog"
	"os"
	"strings"
	"time"

	kratoslog "github.com/go-kratos/kratos/v3/log"

	"github.com/yvvlee/kirby/server/internal/conf"
)

// NewLogger shares one structured stream with framework and database events.
// Parameters: cfg supplies logging settings and application identity.
// Returns: the process logger.
// Throws: an error for invalid logging configuration.
func NewLogger(cfg *conf.Config) (*slog.Logger, error) {
	logger, err := NewLoggerWithWriter(os.Stderr, cfg.GetLog())
	if err != nil {
		return nil, err
	}
	slog.SetDefault(logger)
	return logger, nil
}

// NewLoggerWithWriter preserves the public log format for every consumer.
// Parameters: writer receives JSON records; cfg supplies the severity threshold.
// Returns: a standard structured logger.
// Throws: an error for a missing destination or invalid severity.
func NewLoggerWithWriter(writer io.Writer, cfg *conf.LogConfig) (*slog.Logger, error) {
	if writer == nil {
		return nil, fmt.Errorf("log writer is nil")
	}
	level, err := parseLevel(cfg.GetLevel())
	if err != nil {
		return nil, err
	}
	options := &slog.HandlerOptions{
		AddSource:   true,
		Level:       level,
		ReplaceAttr: logAttribute,
	}
	return kratoslog.NewLogger(slog.NewJSONHandler(writer, options)), nil
}

func parseLevel(value string) (slog.Level, error) {
	switch strings.ToUpper(strings.TrimSpace(value)) {
	case "DEBUG":
		return slog.LevelDebug, nil
	case "WARN", "WARNING":
		return slog.LevelWarn, nil
	case "ERROR":
		return slog.LevelError, nil
	case "", "INFO":
		return slog.LevelInfo, nil
	default:
		return 0, fmt.Errorf("unsupported log level %q", value)
	}
}

func logAttribute(groups []string, attr slog.Attr) slog.Attr {
	if attr.Value.Kind() == slog.KindDuration {
		return slog.Float64(attr.Key, attr.Value.Duration().Seconds())
	}
	if len(groups) != 0 {
		return attr
	}
	if attr.Key == slog.TimeKey {
		return slog.String(attr.Key, attr.Value.Time().Format(time.DateTime))
	}
	return attr
}
