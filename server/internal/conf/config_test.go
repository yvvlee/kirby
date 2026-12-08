package conf

import (
	"fmt"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewConfigLoadsFileSource(t *testing.T) {
	t.Setenv(ConfigPathEnvironment, writeConfig(t, validConfig("redis", "s3")))
	cfg, cleanup, err := NewConfig()
	require.NoError(t, err)
	t.Cleanup(cleanup)
	assert.Equal(t, 15*60*1000, cfg.JWT.AccessTTL)
	assert.Equal(t, "mysql-secret", cfg.Database.DSN)
}

func TestExampleConfigurationNeedsOnlyDependencyCredentials(t *testing.T) {
	t.Setenv(ConfigPathEnvironment, filepath.Join("..", "..", "..", "deploy", "config.example.yaml"))
	cfg, cleanup, err := NewConfig()
	require.NoError(t, err)
	t.Cleanup(cleanup)
	assert.Equal(t, "kirby", cfg.JWT.Issuer)
	require.NoError(t, cfg.Validate())
}

func TestNewConfigRejectsMissingRequiredField(t *testing.T) {
	content := strings.Replace(validConfig("redis", "s3"), "  dsn: mysql-secret\n", "", 1)
	t.Setenv(ConfigPathEnvironment, writeConfig(t, content))
	_, _, err := NewConfig()
	require.Error(t, err)
	assert.Contains(t, err.Error(), "database.dsn is required")
}

func TestNewConfigRejectsLegacyMySQLSection(t *testing.T) {
	content := strings.Replace(validConfig("redis", "s3"), "\ndatabase:\n", "\nmysql:\n", 1)
	t.Setenv(ConfigPathEnvironment, writeConfig(t, content))
	_, _, err := NewConfig()
	require.Error(t, err)
	assert.Contains(t, err.Error(), "database.driver")
}

func TestListenerPortsMustNotConflict(t *testing.T) {
	content := strings.Replace(validConfig("redis", "s3"), "port: 9000", "port: 8000", 1)
	t.Setenv(ConfigPathEnvironment, writeConfig(t, content))
	_, _, err := NewConfig()
	require.ErrorContains(t, err, "http.port and grpc.port must be different")
}

func TestListenerPortRange(t *testing.T) {
	for _, port := range []int{-1, 0, 65536} {
		err := validateListener("http", ListenerConfig{
			Port:    port,
			Timeout: 1000,
		})
		require.ErrorContains(t, err, "http.port must be between 1 and 65535")
	}
	for _, port := range []int{1, 65535} {
		require.NoError(t, validateListener("grpc", ListenerConfig{
			Port:    port,
			Timeout: 1000,
		}))
	}
}

func TestTrustedProxiesDefaultToReverseProxySupport(t *testing.T) {
	base := validConfig("redis", "s3")
	configs := []string{
		strings.Replace(base, "security:\n  trusted_proxies: []\n", "", 1),
		strings.Replace(base, "  trusted_proxies: []\n", "", 1),
		strings.Replace(base, "trusted_proxies: []", "trusted_proxies: null", 1),
	}
	want := []netip.Prefix{
		netip.MustParsePrefix("0.0.0.0/0"),
		netip.MustParsePrefix("::/0"),
	}
	for _, content := range configs {
		t.Setenv(ConfigPathEnvironment, writeConfig(t, content))
		cfg, cleanup, err := NewConfig()
		require.NoError(t, err)
		t.Cleanup(cleanup)
		prefixes, err := ParseTrustedProxyCIDRs(cfg.Security.TrustedProxies)
		require.NoError(t, err)
		assert.Equal(t, want, prefixes)
	}
}

func TestTrustedProxiesAreStrictCanonicalCIDRs(t *testing.T) {
	base := validConfig("redis", "s3")
	for _, value := range []string{
		`"10.0.0.1"`,
		`" 10.0.0.0/8"`,
		`"10.0.0.1/8"`,
		`"010.0.0.0/8"`,
		`"::ffff:10.0.0.0/120"`,
	} {
		t.Run(value, func(t *testing.T) {
			content := strings.Replace(base, "  trusted_proxies: []", "  trusted_proxies:\n    - "+value, 1)
			t.Setenv(ConfigPathEnvironment, writeConfig(t, content))
			_, _, err := NewConfig()
			require.Error(t, err)
			assert.Contains(t, err.Error(), "security.trusted_proxies")
		})
	}

	duplicate := strings.Replace(
		base,
		"  trusted_proxies: []",
		"  trusted_proxies:\n    - \"10.0.0.0/8\"\n    - \"10.0.0.0/8\"",
		1,
	)
	t.Setenv(ConfigPathEnvironment, writeConfig(t, duplicate))
	_, _, err := NewConfig()
	require.Error(t, err)
	assert.Contains(t, err.Error(), "duplicate CIDR")
}

func TestTrustedProxiesAllowEmptyAndExactNetworks(t *testing.T) {
	content := strings.Replace(
		validConfig("redis", "s3"),
		"  trusted_proxies: []",
		"  trusted_proxies:\n    - \"10.0.0.0/8\"\n    - \"2001:db8::/32\"",
		1,
	)
	t.Setenv(ConfigPathEnvironment, writeConfig(t, content))
	cfg, cleanup, err := NewConfig()
	require.NoError(t, err)
	t.Cleanup(cleanup)
	assert.Equal(t, []string{"10.0.0.0/8", "2001:db8::/32"}, cfg.Security.TrustedProxies)

	t.Setenv(ConfigPathEnvironment, writeConfig(t, validConfig("redis", "s3")))
	cfg, cleanup, err = NewConfig()
	require.NoError(t, err)
	t.Cleanup(cleanup)
	assert.NotNil(t, cfg.Security.TrustedProxies)
	assert.Empty(t, cfg.Security.TrustedProxies)
	prefixes, err := ParseTrustedProxyCIDRs(cfg.Security.TrustedProxies)
	require.NoError(t, err)
	assert.Empty(t, prefixes)
}

func TestConfigRequiresRedisAddress(t *testing.T) {
	content := strings.Replace(validConfig("redis", "s3"), `address: "redis:6379"`, `address: ""`, 1)
	t.Setenv(ConfigPathEnvironment, writeConfig(t, content))
	_, _, err := NewConfig()
	require.ErrorContains(t, err, "redis.address is required")
}

func TestConfigRejectsLocalStorage(t *testing.T) {
	t.Setenv(ConfigPathEnvironment, writeConfig(t, validConfig("redis", "local")))
	_, _, err := NewConfig()
	require.ErrorContains(t, err, `object_storage.driver must be "s3"`)
}

func TestS3ConfigurationRequiresInternalConnection(t *testing.T) {
	base := validConfig("redis", "s3")
	tests := []struct {
		name     string
		previous string
		next     string
		want     string
	}{
		{
			name:     "missing internal endpoint",
			previous: "    endpoint: minio:9000\n",
			want:     "object_storage.s3.endpoint",
		},
		{
			name:     "internal endpoint has scheme",
			previous: "endpoint: minio:9000",
			next:     "endpoint: http://minio:9000",
			want:     "object_storage.s3.endpoint",
		},
		{
			name:     "internal endpoint has path",
			previous: "endpoint: minio:9000",
			next:     "endpoint: minio:9000/upload",
			want:     "object_storage.s3.endpoint",
		},
		{
			name:     "internal endpoint has credentials",
			previous: "endpoint: minio:9000",
			next:     "endpoint: user@minio:9000",
			want:     "object_storage.s3.endpoint",
		},
		{
			name:     "internal endpoint has invalid port",
			previous: "endpoint: minio:9000",
			next:     "endpoint: minio:70000",
			want:     "object_storage.s3.endpoint",
		},
		{
			name:     "missing bucket",
			previous: "    bucket: kirby\n",
			want:     "object_storage.s3.bucket is required",
		},
		{
			name:     "missing access key",
			previous: "    access_key: access-secret\n",
			want:     "object_storage.s3 access_key and secret_key are required",
		},
		{
			name:     "missing secret key",
			previous: "    secret_key: object-secret\n",
			want:     "object_storage.s3 access_key and secret_key are required",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			content := strings.Replace(base, test.previous, test.next, 1)
			t.Setenv(ConfigPathEnvironment, writeConfig(t, content))
			_, _, err := NewConfig()
			require.Error(t, err)
			assert.Contains(t, err.Error(), test.want)
		})
	}
}

// TestS3ConfigurationLoadsWithoutPublicDomain verifies that internal S3 settings
// suffice when the application serves browser uploads and downloads itself.
// Parameters: t controls the configuration-loading regression test.
// Returns: none.
// Throws: none; invalid configurations fail the test.
func TestS3ConfigurationLoadsWithoutPublicDomain(t *testing.T) {
	base := validConfig("redis", "s3")
	for _, replacement := range []string{"", "    public_base_url: \"\"\n"} {
		content := strings.Replace(base, "    public_base_url: \"https://cdn.example.com/kirby/assets\"\n", replacement, 1)
		t.Setenv(ConfigPathEnvironment, writeConfig(t, content))
		cfg, cleanup, err := NewConfig()
		require.NoError(t, err)
		t.Cleanup(cleanup)
		assert.Equal(t, "minio:9000", cfg.ObjectStorage.S3.Endpoint)
		assert.Empty(t, cfg.ObjectStorage.S3.PublicBaseURL)
	}
}

func TestS3PublicBaseURLIsStrictAndAllowsFixedPath(t *testing.T) {
	base := validConfig("redis", "s3")
	invalidValues := []string{
		" ",
		" https://cdn.example.com/kirby",
		"https://cdn.example.com/kirby ",
		"/kirby/assets",
		"ftp://cdn.example.com/kirby",
		"https://user@cdn.example.com/kirby",
		"https://cdn.example.com/kirby?token=value",
		"https://cdn.example.com/kirby#fragment",
		"https://cdn.example.com/kirby/../private",
		"https://cdn.example.com/kirby%2Fprivate",
		"https://*.example.com/kirby",
	}
	for _, value := range invalidValues {
		t.Run(value, func(t *testing.T) {
			content := strings.Replace(
				base,
				"https://cdn.example.com/kirby/assets",
				value,
				1,
			)
			t.Setenv(ConfigPathEnvironment, writeConfig(t, content))
			_, _, err := NewConfig()
			require.Error(t, err)
			assert.Contains(t, err.Error(), "object_storage.s3.public_base_url")
		})
	}

	for _, value := range []string{
		"http://localhost:9000/kirby",
		"https://cdn.example.com/kirby/assets/",
	} {
		t.Run("valid "+value, func(t *testing.T) {
			content := strings.Replace(
				base,
				"https://cdn.example.com/kirby/assets",
				value,
				1,
			)
			t.Setenv(ConfigPathEnvironment, writeConfig(t, content))
			_, cleanup, err := NewConfig()
			require.NoError(t, err)
			t.Cleanup(cleanup)
		})
	}
}

func TestNewConfigRequiresEnvironmentPath(t *testing.T) {
	for _, value := range []string{"", "   "} {
		t.Setenv(ConfigPathEnvironment, value)
		_, _, err := NewConfig()
		require.EqualError(t, err, "configuration file required: set KIRBY_CONFIG_PATH")
	}
}

func writeConfig(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "kirby.yaml")
	require.NoError(t, os.WriteFile(path, []byte(content), 0o600))
	return path
}

func validConfig(_ string, storageDriver string) string {
	return fmt.Sprintf(`http:
  port: 8000
  timeout: 10000
grpc:
  port: 9000
  timeout: 10000
database:
  driver: mysql
  dsn: mysql-secret
  max_open_conns: 20
  max_idle_conns: 10
  conn_max_lifetime: 300000
redis:
  address: "redis:6379"
  username: ""
  password: redis-secret
  db: 0
  key_prefix: "kirby:"
jwt:
  issuer: kirby
  access_ttl: 900000
  refresh_ttl: 604800000
security:
  trusted_proxies: []
object_storage:
  driver: %s
  s3:
    endpoint: minio:9000
    region: us-east-1
    bucket: kirby
    access_key: access-secret
    secret_key: object-secret
    use_ssl: false
    public_base_url: "https://cdn.example.com/kirby/assets"
log:
  level: info
`, storageDriver)
}

func TestUploadEndpointValidation(t *testing.T) {
	for _, value := range []string{"https://s3.example.com", "http://127.0.0.1:19000"} {
		require.NoError(t, validateUploadEndpoint(value))
	}
	for _, value := range []string{"minio:9000", "https://s3.example.com/bucket", "https://user:pass@s3.example.com", "https://s3.example.com?x=1", "https://s3.example.com#x", "https://s3.example.com:99999"} {
		require.Error(t, validateUploadEndpoint(value))
	}
}
