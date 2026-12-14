package conf

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func setDockerConfigEnvironment(t *testing.T) {
	t.Helper()
	t.Setenv(ConfigPathEnvironment, filepath.Join("..", "..", "..", "deploy", "config.docker.yaml"))
	t.Setenv("KIRBY_DB_DSN", "postgres://kirby:test@postgres:5432/kirby?sslmode=disable")
	t.Setenv("KIRBY_S3_ACCESS_KEY", "00123")
	t.Setenv("KIRBY_S3_SECRET_KEY", "false")
	t.Setenv("KIRBY_S3_PUBLIC_BASE_URL", "https://cdn.example.com/kirby")
}

func TestDockerConfigDefaults(t *testing.T) {
	setDockerConfigEnvironment(t)
	cfg, cleanup, err := NewConfig()
	require.NoError(t, err)
	t.Cleanup(cleanup)
	require.Equal(t, int32(8080), cfg.GetHttp().GetPort())
	require.Equal(t, int32(120000), cfg.GetHttp().GetTimeout())
	require.Equal(t, int32(9090), cfg.GetGrpc().GetPort())
	require.Equal(t, int32(10000), cfg.GetGrpc().GetTimeout())
	require.Equal(t, DatabaseDriverPGSQL, cfg.GetDatabase().GetDriver())
	require.Equal(t, int32(50), cfg.GetDatabase().GetMaxOpenConns())
	require.True(t, cfg.GetDatabase().IsLogEnabled())
	require.Equal(t, "redis:6379", cfg.GetRedis().GetAddress())
	require.Equal(t, "kirby:", cfg.GetRedis().GetKeyPrefix())
	require.Equal(t, "kirby", cfg.GetJwt().GetIssuer())
	require.Equal(t, int32(900000), cfg.GetJwt().GetAccessTtl())
	require.Equal(t, "00123", cfg.GetObjectStorage().GetS3().GetAccessKey())
	require.Equal(t, "false", cfg.GetObjectStorage().GetS3().GetSecretKey())
	require.False(t, cfg.GetObjectStorage().GetS3().UseSSL())
	require.Equal(t, "info", cfg.GetLog().GetLevel())
}

func TestDockerConfigEnvironmentOverrides(t *testing.T) {
	setDockerConfigEnvironment(t)
	t.Setenv("KIRBY_HTTP_PORT", "18080")
	t.Setenv("KIRBY_HTTP_TIMEOUT", "60000")
	t.Setenv("KIRBY_GRPC_PORT", "19090")
	t.Setenv("KIRBY_GRPC_TIMEOUT", "5000")
	t.Setenv("KIRBY_DB_DRIVER", "mysql")
	t.Setenv("KIRBY_DB_DSN", "kirby:secret@tcp(mysql:3306)/kirby")
	t.Setenv("KIRBY_DB_MAX_OPEN_CONNS", "12")
	t.Setenv("KIRBY_DB_LOG_ENABLED", "off")
	t.Setenv("KIRBY_REDIS_ADDRESS", "redis.example:6380")
	t.Setenv("KIRBY_REDIS_USERNAME", "001")
	t.Setenv("KIRBY_REDIS_PASSWORD", "000123")
	t.Setenv("KIRBY_REDIS_DB", "2")
	t.Setenv("KIRBY_JWT_ISSUER", "kirby-prod")
	t.Setenv("KIRBY_JWT_ACCESS_TTL", "600000")
	t.Setenv("KIRBY_S3_ENDPOINT", "s3.example:443")
	t.Setenv("KIRBY_S3_BUCKET", "assets")
	t.Setenv("KIRBY_S3_REGION", "test-region")
	t.Setenv("KIRBY_S3_USE_SSL", "on")
	t.Setenv("KIRBY_LOG_LEVEL", "debug")
	cfg, cleanup, err := NewConfig()
	require.NoError(t, err)
	t.Cleanup(cleanup)
	require.Equal(t, int32(18080), cfg.GetHttp().GetPort())
	require.Equal(t, int32(60000), cfg.GetHttp().GetTimeout())
	require.Equal(t, int32(19090), cfg.GetGrpc().GetPort())
	require.Equal(t, int32(5000), cfg.GetGrpc().GetTimeout())
	require.Equal(t, DatabaseDriverMySQL, cfg.GetDatabase().GetDriver())
	require.Equal(t, int32(12), cfg.GetDatabase().GetMaxOpenConns())
	require.False(t, cfg.GetDatabase().IsLogEnabled())
	require.Equal(t, "redis.example:6380", cfg.GetRedis().GetAddress())
	require.Equal(t, "001", cfg.GetRedis().GetUsername())
	require.Equal(t, "000123", cfg.GetRedis().GetPassword())
	require.Equal(t, int32(2), cfg.GetRedis().GetDb())
	require.Equal(t, "kirby-prod", cfg.GetJwt().GetIssuer())
	require.Equal(t, int32(600000), cfg.GetJwt().GetAccessTtl())
	require.Equal(t, "s3.example:443", cfg.GetObjectStorage().GetS3().GetEndpoint())
	require.Equal(t, "assets", cfg.GetObjectStorage().GetS3().GetBucket())
	require.Equal(t, "test-region", cfg.GetObjectStorage().GetS3().GetRegion())
	require.True(t, cfg.GetObjectStorage().GetS3().UseSSL())
	require.Equal(t, "debug", cfg.GetLog().GetLevel())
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
			want:  "invalid value for int32 field port",
		},
		{
			name:  "KIRBY_REDIS_DB",
			value: "-1",
			want:  "redis.db cannot be negative",
		},
		{
			name:  "KIRBY_S3_USE_SSL",
			value: "invalid",
			want:  "object_storage.s3.use_ssl must be on or off",
		},
		{
			name:  "KIRBY_DB_DSN",
			value: "",
			want:  "database.dsn is required",
		},
		{
			name:  "KIRBY_DB_LOG_ENABLED",
			value: "invalid",
			want:  "database.log_enabled must be on or off",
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
