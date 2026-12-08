package infra

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/require"

	"github.com/yvvlee/kirby/server/internal/conf"
)

func TestDatabaseLogsRetainFailuresWithoutCredentialArguments(t *testing.T) {
	database, mock, err := sqlmock.NewWithDSN(t.Name())
	require.NoError(t, err)
	defer database.Close()
	var output bytes.Buffer
	logger, err := NewLoggerWithWriter(&output, conf.LogConfig{Level: "DEBUG"})
	require.NoError(t, err)
	cfg := conf.DatabaseConfig{
		Driver: conf.DatabaseDriverMySQL,
		DSN:    t.Name(),
	}
	engine, err := connectEngine(context.Background(), cfg, "sqlmock", logger)
	require.NoError(t, err)
	defer engine.Close()
	failure := errors.New("connection unavailable")
	query := "UPDATE users SET password_hash = ? WHERE id = ?"
	credential := "credential-value-must-not-be-logged"
	mock.ExpectExec(regexp.QuoteMeta(query)).WithArgs(credential, 1).WillReturnError(failure)

	_, err = engine.Exec(context.Background(), query, credential, 1)

	require.ErrorIs(t, err, failure)
	require.Contains(t, output.String(), failure.Error())
	require.NotContains(t, output.String(), credential)
	for _, line := range bytes.Split(bytes.TrimSpace(output.Bytes()), []byte("\n")) {
		var record map[string]any
		require.NoError(t, json.Unmarshal(line, &record))
		require.Contains(t, record, "_MSG_")
		require.Contains(t, record, "_LEVEL_")
		require.Contains(t, record, "_TS_")
		require.Contains(t, record, "_CALLER_")
		require.NotContains(t, record, "msg")
	}
	require.NoError(t, mock.ExpectationsWereMet())
}
