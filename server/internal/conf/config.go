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

// DatabaseDriver selects the relational database dialect.
type DatabaseDriver = string

const (
	DatabaseDriverMySQL DatabaseDriver = "mysql"
	DatabaseDriverPGSQL DatabaseDriver = "pgsql"
)

// WindowDuration returns the configured window as a time.Duration.
func (r *RateLimitRuleConfig) WindowDuration() time.Duration {
	return time.Duration(r.GetWindow()) * time.Millisecond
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
func (c *RateLimitConfig) WithDefaults() *RateLimitConfig {
	return &RateLimitConfig{
		Admin:   applyRateLimitDefault(c.GetAdmin(), defaultAdminRateLimit, defaultRateWindowMS),
		Auth:    applyRateLimitDefault(c.GetAuth(), defaultAuthRateLimit, defaultRateWindowMS),
		Runtime: applyRateLimitDefault(c.GetRuntime(), defaultRuntimeRateLimit, defaultRateWindowMS),
		Login:   applyRateLimitDefault(c.GetLogin(), defaultLoginRateLimit, defaultLoginWindowMS),
	}
}

func applyRateLimitDefault(rule *RateLimitRuleConfig, defaultRate, defaultWindowMS int32) *RateLimitRuleConfig {
	out := &RateLimitRuleConfig{
		Rate:   rule.GetRate(),
		Burst:  rule.GetBurst(),
		Window: rule.GetWindow(),
	}
	if out.Rate == 0 {
		out.Rate = defaultRate
	}
	if out.Burst == 0 {
		out.Burst = out.Rate
	}
	if out.Window == 0 {
		out.Window = defaultWindowMS
	}
	return out
}

func (c *RateLimitConfig) validate() error {
	for _, item := range []struct {
		name string
		rule *RateLimitRuleConfig
	}{
		{
			name: "rate_limit.admin",
			rule: c.GetAdmin(),
		},
		{
			name: "rate_limit.auth",
			rule: c.GetAuth(),
		},
		{
			name: "rate_limit.runtime",
			rule: c.GetRuntime(),
		},
		{
			name: "rate_limit.login",
			rule: c.GetLogin(),
		},
	} {
		if item.rule.GetRate() < 0 {
			return fmt.Errorf("%s.rate cannot be negative", item.name)
		}
		if item.rule.GetBurst() < 0 {
			return fmt.Errorf("%s.burst cannot be negative", item.name)
		}
		if item.rule.GetWindow() < 0 {
			return fmt.Errorf("%s.window cannot be negative", item.name)
		}
	}
	return nil
}

// Validate rejects incomplete, ambiguous, or unsafe deployment combinations.
//
// Parameters: none.
// Returns: nil for a valid configuration.
// Throws: an error naming the first invalid setting.
func (c *Config) Validate() error {
	if err := validateListener("http", c.GetHttp()); err != nil {
		return err
	}
	if err := validateListener("grpc", c.GetGrpc()); err != nil {
		return err
	}
	if c.GetHttp().GetPort() == c.GetGrpc().GetPort() {
		return fmt.Errorf("http.port and grpc.port must be different")
	}
	if err := c.GetDatabase().validate(); err != nil {
		return err
	}
	if err := c.GetRedis().validate(); err != nil {
		return err
	}
	if err := c.GetJwt().validate(); err != nil {
		return err
	}
	if err := c.GetSecurity().validate(); err != nil {
		return err
	}
	if err := c.GetRateLimit().validate(); err != nil {
		return err
	}
	if err := c.GetObjectStorage().validate(); err != nil {
		return err
	}
	return nil
}

// IsLogEnabled reports whether SQL execution logging is enabled (defaults to true unless "off").
func (database *DatabaseConfig) IsLogEnabled() bool {
	return database.GetLogEnabled() != "off"
}

func (database *DatabaseConfig) validate() error {
	if database.GetDriver() != DatabaseDriverMySQL && database.GetDriver() != DatabaseDriverPGSQL {
		return fmt.Errorf("database.driver must be %q or %q", DatabaseDriverMySQL, DatabaseDriverPGSQL)
	}
	if database.GetDsn() == "" {
		return fmt.Errorf("database.dsn is required")
	}
	if database.GetMaxOpenConns() <= 0 {
		return fmt.Errorf("database.max_open_conns must be greater than zero")
	}
	if database.GetMaxIdleConns() < 0 || database.GetMaxIdleConns() > database.GetMaxOpenConns() {
		return fmt.Errorf("database.max_idle_conns must be between zero and max_open_conns")
	}
	if database.GetConnMaxLifetime() <= 0 {
		return fmt.Errorf("database.conn_max_lifetime must be greater than zero")
	}
	if logEnabled := database.GetLogEnabled(); logEnabled != "" && logEnabled != "on" && logEnabled != "off" {
		return fmt.Errorf("database.log_enabled must be on or off")
	}
	return nil
}

func validateListener(name string, listener *ListenerConfig) error {
	if listener.GetPort() < 1 || listener.GetPort() > 65535 {
		return fmt.Errorf("%s.port must be between 1 and 65535", name)
	}
	if listener.GetTimeout() <= 0 {
		return fmt.Errorf("%s.timeout must be greater than zero", name)
	}
	return nil
}

func (c *RedisConfig) validate() error {
	if strings.TrimSpace(c.GetAddress()) == "" {
		return fmt.Errorf("redis.address is required")
	}
	if c.GetDb() < 0 {
		return fmt.Errorf("redis.db cannot be negative")
	}
	return nil
}

func (c *JWTConfig) validate() error {
	if strings.TrimSpace(c.GetIssuer()) == "" {
		return fmt.Errorf("jwt.issuer is required")
	}
	if c.GetAccessTtl() <= 0 {
		return fmt.Errorf("jwt.access_ttl must be greater than zero")
	}
	if c.GetRefreshTtl() <= c.GetAccessTtl() {
		return fmt.Errorf("jwt.refresh_ttl must be greater than access_ttl")
	}
	return nil
}

func (c *SecurityConfig) validate() error {
	if _, err := ParseTrustedProxyCIDRs(c.GetTrustedProxies()); err != nil {
		return err
	}
	return nil
}

// ParseTrustedProxyCIDRs parses proxy networks while allowing reverse proxies
// without additional deployment configuration.
//
// Parameters:
//   - values: optional canonical CIDRs; empty (nil or []) trusts all proxies.
//
// Returns: parsed networks or a configuration error.
// Throws: none.
func ParseTrustedProxyCIDRs(values []string) ([]netip.Prefix, error) {
	if len(values) == 0 {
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

func (c *ObjectStorageConfig) validate() error {
	return c.GetS3().Validate()
}

// UseSSL reports whether TLS is enabled for backend S3 connections ("on").
func (c *S3Config) UseSSL() bool {
	return c.GetUseSsl() == "on"
}

// Validate checks S3 connection settings and browser-facing origins before they
// are used in upload tickets, content security policy, and resource links.
//
// Parameters: none; the receiver contains S3 connection, upload, and CDN settings.
// Returns: an error for incomplete connection settings or an invalid CDN URL.
// Throws: none.
func (c *S3Config) Validate() error {
	if err := validateEndpoint("object_storage.s3.endpoint", c.GetEndpoint()); err != nil {
		return err
	}
	if c.GetUploadEndpoint() != "" {
		if err := validateUploadEndpoint(c.GetUploadEndpoint()); err != nil {
			return err
		}
	}
	if strings.TrimSpace(c.GetBucket()) == "" {
		return fmt.Errorf("object_storage.s3.bucket is required")
	}
	if c.GetAccessKey() == "" || c.GetSecretKey() == "" {
		return fmt.Errorf("object_storage.s3 access_key and secret_key are required")
	}
	if useSSL := c.GetUseSsl(); useSSL != "" && useSSL != "on" && useSSL != "off" {
		return fmt.Errorf("object_storage.s3.use_ssl must be on or off")
	}
	return validatePublicBaseURL(c.GetPublicBaseUrl())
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
