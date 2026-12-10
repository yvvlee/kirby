// Package conf loads and validates Kirby's configuration sources.
package conf

import (
	"fmt"
	"net/netip"
	"net/url"
	"path"
	"strconv"
	"strings"
	"time"
)

// AppConfig 应用基本配置
type AppConfig struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}

// Config 全局Config，时长字段一律使用毫秒
type Config struct {
	App           *AppConfig          `json:"app"`
	HTTP          ListenerConfig      `json:"http"`
	GRPC          ListenerConfig      `json:"grpc"`
	Database      DatabaseConfig      `json:"database"`
	Redis         RedisConfig         `json:"redis"`
	JWT           JWTConfig           `json:"jwt"`
	Security      SecurityConfig      `json:"security"`
	RateLimit     RateLimitConfig     `json:"rate_limit"`
	ObjectStorage ObjectStorageConfig `json:"object_storage"`
	Log           LogConfig           `json:"log"`
}

// ListenerConfig configures one network listener.
type ListenerConfig struct {
	Port    int `json:"port"`
	Timeout int `json:"timeout"`
}

// DatabaseDriver selects the relational database dialect.
type DatabaseDriver string

const (
	DatabaseDriverMySQL DatabaseDriver = "mysql"
	DatabaseDriverPGSQL DatabaseDriver = "pgsql"
)

// DatabaseConfig configures the shared relational database.
type DatabaseConfig struct {
	Driver          DatabaseDriver `json:"driver"`
	DSN             string         `json:"dsn"`
	MaxOpenConns    int            `json:"max_open_conns"`
	MaxIdleConns    int            `json:"max_idle_conns"`
	ConnMaxLifetime int            `json:"conn_max_lifetime"`
}

// RedisConfig configures a shared Redis cache.
type RedisConfig struct {
	Address   string `json:"address"`
	Username  string `json:"username"`
	Password  string `json:"password"`
	DB        int    `json:"db"`
	KeyPrefix string `json:"key_prefix"`
}

// JWTConfig configures token identity and lifetimes; signing keys are stored in the database.
type JWTConfig struct {
	Issuer     string `json:"issuer"`
	AccessTTL  int    `json:"access_ttl"`
	RefreshTTL int    `json:"refresh_ttl"`
}

// SecurityConfig identifies proxies trusted to forward client request metadata.
type SecurityConfig struct {
	TrustedProxies []string `json:"trusted_proxies"`
}

// RateLimitRuleConfig configures one rate-limiting quota.
// Rate is requests per Window (milliseconds); Burst defaults to Rate when zero.
type RateLimitRuleConfig struct {
	Rate   int `json:"rate"`
	Burst  int `json:"burst"`
	Window int `json:"window"`
}

// WindowDuration returns the configured window as a time.Duration.
func (r RateLimitRuleConfig) WindowDuration() time.Duration {
	return time.Duration(r.Window) * time.Millisecond
}

// RateLimitConfig configures transport and authentication rate limits.
// Zero fields fall back to built-in defaults via WithDefaults.
type RateLimitConfig struct {
	Admin   RateLimitRuleConfig `json:"admin"`
	Auth    RateLimitRuleConfig `json:"auth"`
	Runtime RateLimitRuleConfig `json:"runtime"`
	Login   RateLimitRuleConfig `json:"login"`
}

const (
	defaultAdminRateLimit   = 600
	defaultAuthRateLimit    = 60
	defaultRuntimeRateLimit = 1200
	defaultRateWindowMS     = 60 * 1000
	defaultLoginRateLimit   = 5
	defaultLoginWindowMS    = 15 * 60 * 1000
)

// WithDefaults fills any zero rule fields with safe built-in defaults.
func (c RateLimitConfig) WithDefaults() RateLimitConfig {
	c.Admin = applyRateLimitDefault(c.Admin, defaultAdminRateLimit, defaultRateWindowMS)
	c.Auth = applyRateLimitDefault(c.Auth, defaultAuthRateLimit, defaultRateWindowMS)
	c.Runtime = applyRateLimitDefault(c.Runtime, defaultRuntimeRateLimit, defaultRateWindowMS)
	c.Login = applyRateLimitDefault(c.Login, defaultLoginRateLimit, defaultLoginWindowMS)
	return c
}

func applyRateLimitDefault(rule RateLimitRuleConfig, defaultRate, defaultWindowMS int) RateLimitRuleConfig {
	if rule.Rate == 0 {
		rule.Rate = defaultRate
	}
	if rule.Burst == 0 {
		rule.Burst = rule.Rate
	}
	if rule.Window == 0 {
		rule.Window = defaultWindowMS
	}
	return rule
}

func (c RateLimitConfig) validate() error {
	for _, item := range []struct {
		name string
		rule RateLimitRuleConfig
	}{
		{
			name: "rate_limit.admin",
			rule: c.Admin,
		},
		{
			name: "rate_limit.auth",
			rule: c.Auth,
		},
		{
			name: "rate_limit.runtime",
			rule: c.Runtime,
		},
		{
			name: "rate_limit.login",
			rule: c.Login,
		},
	} {
		if item.rule.Rate < 0 {
			return fmt.Errorf("%s.rate cannot be negative", item.name)
		}
		if item.rule.Burst < 0 {
			return fmt.Errorf("%s.burst cannot be negative", item.name)
		}
		if item.rule.Window < 0 {
			return fmt.Errorf("%s.window cannot be negative", item.name)
		}
	}
	return nil
}

// ObjectStorageConfig configures S3-compatible object storage.
type ObjectStorageConfig struct {
	S3 S3Config `json:"s3"`
}

// S3Config configures an S3-compatible shared object store.
type S3Config struct {
	Endpoint       string `json:"endpoint"`
	UploadEndpoint string `json:"upload_endpoint"`
	Region         string `json:"region"`
	Bucket         string `json:"bucket"`
	AccessKey      string `json:"access_key"`
	SecretKey      string `json:"secret_key"`
	UseSSL         bool   `json:"use_ssl"`
	PublicBaseURL  string `json:"public_base_url"`
}

// LogConfig controls structured application logging.
type LogConfig struct {
	Level string `json:"level"`
}

// Validate rejects incomplete, ambiguous, or unsafe deployment combinations.
//
// Parameters: none.
// Returns: nil for a valid configuration.
// Throws: an error naming the first invalid setting.
func (c Config) Validate() error {
	if err := validateListener("http", c.HTTP); err != nil {
		return err
	}
	if err := validateListener("grpc", c.GRPC); err != nil {
		return err
	}
	if c.HTTP.Port == c.GRPC.Port {
		return fmt.Errorf("http.port and grpc.port must be different")
	}
	if err := c.Database.validate(); err != nil {
		return err
	}
	if err := c.Redis.validate(); err != nil {
		return err
	}
	if err := c.JWT.validate(); err != nil {
		return err
	}
	if err := c.Security.validate(); err != nil {
		return err
	}
	if err := c.RateLimit.validate(); err != nil {
		return err
	}
	if err := c.ObjectStorage.validate(); err != nil {
		return err
	}
	return nil
}

func (database DatabaseConfig) validate() error {
	if database.Driver != DatabaseDriverMySQL && database.Driver != DatabaseDriverPGSQL {
		return fmt.Errorf("database.driver must be %q or %q", DatabaseDriverMySQL, DatabaseDriverPGSQL)
	}
	if database.DSN == "" {
		return fmt.Errorf("database.dsn is required")
	}
	if database.MaxOpenConns <= 0 {
		return fmt.Errorf("database.max_open_conns must be greater than zero")
	}
	if database.MaxIdleConns < 0 || database.MaxIdleConns > database.MaxOpenConns {
		return fmt.Errorf("database.max_idle_conns must be between zero and max_open_conns")
	}
	if database.ConnMaxLifetime <= 0 {
		return fmt.Errorf("database.conn_max_lifetime must be greater than zero")
	}
	return nil
}

func validateListener(name string, listener ListenerConfig) error {
	if listener.Port < 1 || listener.Port > 65535 {
		return fmt.Errorf("%s.port must be between 1 and 65535", name)
	}
	if listener.Timeout <= 0 {
		return fmt.Errorf("%s.timeout must be greater than zero", name)
	}
	return nil
}

func (c RedisConfig) validate() error {
	if strings.TrimSpace(c.Address) == "" {
		return fmt.Errorf("redis.address is required")
	}
	if c.DB < 0 {
		return fmt.Errorf("redis.db cannot be negative")
	}
	return nil
}

func (c JWTConfig) validate() error {
	if strings.TrimSpace(c.Issuer) == "" {
		return fmt.Errorf("jwt.issuer is required")
	}
	if c.AccessTTL <= 0 {
		return fmt.Errorf("jwt.access_ttl must be greater than zero")
	}
	if c.RefreshTTL <= c.AccessTTL {
		return fmt.Errorf("jwt.refresh_ttl must be greater than access_ttl")
	}
	return nil
}

func (c SecurityConfig) validate() error {
	if _, err := ParseTrustedProxyCIDRs(c.TrustedProxies); err != nil {
		return err
	}
	return nil
}

// ParseTrustedProxyCIDRs parses proxy networks while allowing reverse proxies
// without additional deployment configuration.
//
// Parameters:
//   - values: optional canonical CIDRs; nil trusts all proxies, while [] trusts none.
//
// Returns: parsed networks or a configuration error.
// Throws: none.
func ParseTrustedProxyCIDRs(values []string) ([]netip.Prefix, error) {
	if values == nil {
		return []netip.Prefix{
			netip.MustParsePrefix("0.0.0.0/0"),
			netip.MustParsePrefix("::/0"),
		}, nil
	}
	prefixes := make([]netip.Prefix, 0, len(values))
	seen := make(map[netip.Prefix]struct{}, len(values))
	for _, value := range values {
		if value == "" || strings.TrimSpace(value) != value {
			return nil, fmt.Errorf("security.trusted_proxies contains an empty or whitespace-padded CIDR")
		}
		prefix, err := netip.ParsePrefix(value)
		if err != nil || !prefix.IsValid() || prefix.Addr().Zone() != "" || prefix.Addr().Is4In6() {
			return nil, fmt.Errorf("security.trusted_proxies contains invalid CIDR %q", value)
		}
		masked := prefix.Masked()
		if prefix != masked || value != masked.String() {
			return nil, fmt.Errorf("security.trusted_proxies contains non-canonical CIDR %q", value)
		}
		if _, exists := seen[masked]; exists {
			return nil, fmt.Errorf("security.trusted_proxies contains duplicate CIDR %q", value)
		}
		seen[masked] = struct{}{}
		prefixes = append(prefixes, masked)
	}
	return prefixes, nil
}

func (c ObjectStorageConfig) validate() error {
	return c.S3.Validate()
}

// Validate checks S3 connection settings and browser-facing origins before they
// are used in upload tickets, content security policy, and resource links.
//
// Parameters: none; the receiver contains S3 connection, upload, and CDN settings.
// Returns: an error for incomplete connection settings or an invalid CDN URL.
// Throws: none.
func (c S3Config) Validate() error {
	if err := validateEndpoint("object_storage.s3.endpoint", c.Endpoint); err != nil {
		return err
	}
	if c.UploadEndpoint != "" {
		if err := validateUploadEndpoint(c.UploadEndpoint); err != nil {
			return err
		}
	}
	if strings.TrimSpace(c.Bucket) == "" {
		return fmt.Errorf("object_storage.s3.bucket is required")
	}
	if c.AccessKey == "" || c.SecretKey == "" {
		return fmt.Errorf("object_storage.s3 access_key and secret_key are required")
	}
	return validatePublicBaseURL(c.PublicBaseURL)
}

func validateEndpoint(name, endpoint string) error {
	if strings.TrimSpace(endpoint) != endpoint || endpoint == "" || strings.Contains(endpoint, "://") || strings.ContainsAny(endpoint, "/?#@\\*") {
		return fmt.Errorf("%s must be a host with optional port and no scheme or path", name)
	}
	parsed, err := url.Parse("http://" + endpoint)
	if err != nil || parsed.Host != endpoint || parsed.Hostname() == "" || parsed.Path != "" || parsed.RawQuery != "" || parsed.Fragment != "" || parsed.User != nil || strings.HasSuffix(parsed.Host, ":") {
		return fmt.Errorf("%s must be a host with optional port and no scheme or path", name)
	}
	if port := parsed.Port(); port != "" {
		value, err := strconv.Atoi(port)
		if err != nil || value < 1 || value > 65535 {
			return fmt.Errorf("%s port must be between 1 and 65535", name)
		}
	}
	return nil
}

func validatePublicBaseURL(value string) error {
	const name = "object_storage.s3.public_base_url"
	if value == "" {
		return fmt.Errorf("%s is required", name)
	}
	if strings.TrimSpace(value) != value || strings.ContainsAny(value, "\\*\r\n\t") {
		return fmt.Errorf("%s contains invalid characters", name)
	}
	parsed, err := url.Parse(value)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" || parsed.Hostname() == "" {
		return fmt.Errorf("%s must be an absolute HTTP or HTTPS URL", name)
	}
	if parsed.User != nil {
		return fmt.Errorf("%s cannot contain user information", name)
	}
	if parsed.RawQuery != "" || parsed.ForceQuery || parsed.Fragment != "" {
		return fmt.Errorf("%s cannot contain a query or fragment", name)
	}
	if parsed.RawPath != "" || strings.Contains(parsed.Path, "//") {
		return fmt.Errorf("%s path must be canonical", name)
	}
	trimmedPath := strings.TrimSuffix(parsed.Path, "/")
	if trimmedPath != "" && path.Clean(parsed.Path) != trimmedPath {
		return fmt.Errorf("%s path must be canonical", name)
	}
	if strings.HasSuffix(parsed.Host, ":") {
		return fmt.Errorf("%s port cannot be empty", name)
	}
	if port := parsed.Port(); port != "" {
		portNumber, err := strconv.Atoi(port)
		if err != nil || portNumber < 1 || portNumber > 65535 {
			return fmt.Errorf("%s port must be between 1 and 65535", name)
		}
	}
	return nil
}

// Upload endpoints are origins, not CDN paths: the S3 SDK builds the bucket URL.
func validateUploadEndpoint(value string) error {
	parsed, err := url.Parse(value)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.User != nil || parsed.Path != "" || parsed.RawQuery != "" || parsed.ForceQuery || parsed.Fragment != "" {
		return fmt.Errorf("object_storage.s3.upload_endpoint must be an HTTP or HTTPS origin without a path, credentials, query, or fragment")
	}
	return validateEndpoint("object_storage.s3.upload_endpoint host", parsed.Host)
}
