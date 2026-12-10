package conf

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func setDockerConfigEnvironment(t *testing.T) {
	t.Helper()
	t.Setenv(ConfigPathEnvironment, filepath.Join("..", "..", "..", "deploy", "config.docker.yaml"))
	t.Setenv("KIRBY_DB_DSN", "kirby:test@tcp(mysql:3306)/kirby")
	t.Setenv("KIRBY_S3_ACCESS_KEY", "00123")
	t.Setenv("KIRBY_S3_SECRET_KEY", "false")
	t.Setenv("KIRBY_S3_PUBLIC_BASE_URL", "https://cdn.example.com/kirby")
}

func TestDockerConfigDefaults(t *testing.T) {
	setDockerConfigEnvironment(t)
	cfg, cleanup, err := NewConfig()
	require.NoError(t, err)
	t.Cleanup(cleanup)
	require.Equal(t, 8080, cfg.HTTP.Port)
	require.Equal(t, 9090, cfg.GRPC.Port)
	require.Equal(t, 50, cfg.Database.MaxOpenConns)
	require.Equal(t, "redis:6379", cfg.Redis.Address)
	require.Equal(t, "kirby:", cfg.Redis.KeyPrefix)
	require.Equal(t, "00123", cfg.ObjectStorage.S3.AccessKey)
	require.Equal(t, "false", cfg.ObjectStorage.S3.SecretKey)
	require.False(t, cfg.ObjectStorage.S3.UseSSL)
}

func TestDockerConfigEnvironmentOverrides(t *testing.T) {
	setDockerConfigEnvironment(t)
	t.Setenv("KIRBY_HTTP_PORT", "18080")
	t.Setenv("KIRBY_GRPC_PORT", "19090")
	t.Setenv("KIRBY_DB_DRIVER", "pgsql")
	t.Setenv("KIRBY_DB_DSN", "postgres://kirby:secret@postgres:5432/kirby?sslmode=disable")
	t.Setenv("KIRBY_DB_MAX_OPEN_CONNS", "12")
	t.Setenv("KIRBY_REDIS_ADDRESS", "redis.example:6380")
	t.Setenv("KIRBY_REDIS_USERNAME", "001")
	t.Setenv("KIRBY_REDIS_PASSWORD", "000123")
	t.Setenv("KIRBY_REDIS_DB", "2")
	t.Setenv("KIRBY_S3_ENDPOINT", "s3.example:443")
	t.Setenv("KIRBY_S3_BUCKET", "assets")
	t.Setenv("KIRBY_S3_REGION", "test-region")
	t.Setenv("KIRBY_S3_USE_SSL", "true")
	cfg, cleanup, err := NewConfig()
	require.NoError(t, err)
	t.Cleanup(cleanup)
	require.Equal(t, 18080, cfg.HTTP.Port)
	require.Equal(t, 19090, cfg.GRPC.Port)
	require.Equal(t, DatabaseDriverPGSQL, cfg.Database.Driver)
	require.Equal(t, 12, cfg.Database.MaxOpenConns)
	require.Equal(t, "redis.example:6380", cfg.Redis.Address)
	require.Equal(t, "001", cfg.Redis.Username)
	require.Equal(t, "000123", cfg.Redis.Password)
	require.Equal(t, 2, cfg.Redis.DB)
	require.Equal(t, "s3.example:443", cfg.ObjectStorage.S3.Endpoint)
	require.Equal(t, "assets", cfg.ObjectStorage.S3.Bucket)
	require.Equal(t, "test-region", cfg.ObjectStorage.S3.Region)
	require.True(t, cfg.ObjectStorage.S3.UseSSL)
}

func TestDockerConfigRejectsInvalidEnvironment(t *testing.T) {
	for _, test := range []struct {
		name  string
		value string
		want  string
	}{
		{
			name:  "KIRBY_HTTP_PORT",
			value: "8080.5",
			want:  "http.port must be an integer",
		},
		{
			name:  "KIRBY_REDIS_DB",
			value: "-1",
			want:  "redis.db cannot be negative",
		},
		{
			name:  "KIRBY_S3_USE_SSL",
			value: "invalid",
			want:  "object_storage.s3.use_ssl must be true or false",
		},
		{
			name:  "KIRBY_DB_DSN",
			value: "",
			want:  "database.dsn is required",
		},
		{
			name:  "KIRBY_S3_SECRET_KEY",
			value: "",
			want:  "object_storage.s3 access_key and secret_key are required",
		},
		{
			name:  "KIRBY_S3_PUBLIC_BASE_URL",
			value: "",
			want:  "object_storage.s3.public_base_url is required",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			setDockerConfigEnvironment(t)
			t.Setenv(test.name, test.value)
			_, _, err := NewConfig()
			require.ErrorContains(t, err, test.want)
		})
	}
}
