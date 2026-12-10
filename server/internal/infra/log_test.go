package infra

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"testing"

	kratoslog "github.com/go-kratos/kratos/v3/log"
	"github.com/stretchr/testify/require"

	"github.com/yvvlee/kirby/server/internal/conf"
)

func TestLoggerFormatAndCaller(t *testing.T) {
	var output bytes.Buffer
	logger, err := NewLoggerWithWriter(&output, &conf.LogConfig{Level: "WARNING"})
	require.NoError(t, err)
	logger.Info("hidden")
	require.Empty(t, output.String())
	logger.ErrorContext(context.Background(), "visible", "error", errors.New("failure"), "request_id", "id")
	var record map[string]any
	require.NoError(t, json.Unmarshal(output.Bytes(), &record))
	require.Equal(t, "ERROR", record["level"])
	require.Equal(t, "visible", record["msg"])
	require.Equal(t, "failure", record["error"])
	require.Equal(t, "id", record["request_id"])
	source := record["source"].(map[string]any)
	require.Contains(t, source["file"], "infra/log_test.go")
	require.Positive(t, source["line"])
	require.Contains(t, record, "time")

}

func TestLoggerConfigurationBoundary(t *testing.T) {
	_, err := NewLoggerWithWriter(nil, &conf.LogConfig{})
	require.Error(t, err)
	_, err = NewLoggerWithWriter(&bytes.Buffer{}, &conf.LogConfig{Level: "unknown"})
	require.Error(t, err)
	for _, level := range []string{"", "info", "DEBUG", "warn", "WARNING", "error"} {
		_, err = NewLoggerWithWriter(&bytes.Buffer{}, &conf.LogConfig{Level: level})
		require.NoError(t, err)
	}
}

func TestFrameworkSharesLogFormat(t *testing.T) {
	var output bytes.Buffer
	logger, err := NewLoggerWithWriter(&output, &conf.LogConfig{})
	require.NoError(t, err)
	previous := slog.Default()
	slog.SetDefault(logger)
	t.Cleanup(func() { slog.SetDefault(previous) })
	kratoslog.InfoContext(context.Background(), "framework", "operation", "start")
	var record map[string]any
	require.NoError(t, json.Unmarshal(output.Bytes(), &record))
	require.Equal(t, "framework", record["msg"])
	require.Equal(t, "INFO", record["level"])
	source := record["source"].(map[string]any)
	require.Contains(t, source["file"], "infra/log_test.go")
	require.Positive(t, source["line"])
}

func TestLoggerContextAndGroups(t *testing.T) {
	var output bytes.Buffer
	logger, err := NewLoggerWithWriter(&output, &conf.LogConfig{})
	require.NoError(t, err)
	ctx := kratoslog.ContextWithAttrs(context.Background(), slog.String("request_id", "context-id"))
	logger.InfoContext(ctx, "context")
	require.Contains(t, output.String(), `"request_id":"context-id"`)
	output.Reset()
	logger.WithGroup("details").Info("group", "time", "unchanged")
	require.Contains(t, output.String(), `"details":{"time":"unchanged"}`)
}
