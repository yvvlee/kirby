# Configuration

Kirby loads YAML configuration from the file path in `KIRBY_CONFIG_PATH` (required). Duration fields are plain integers in milliseconds.

For Docker deployments, common fields can be overridden via `KIRBY_*` environment variables (see the full table in [Deployment](deployment.md#environment-variable-overrides)); all other fields are configured by mounting a custom YAML file.

## Schema Reference

Defined in [`server/internal/conf/conf.proto`](../server/internal/conf/conf.proto):

| Field | Description |
|---|---|
| `http.port`, `http.timeout` | HTTP port (`1–65535`, must differ from `grpc.port`) and request timeout (ms) |
| `grpc.port`, `grpc.timeout` | gRPC port (`1–65535`) and request timeout (ms) |
| `database.driver` | `mysql` or `pgsql` |
| `database.dsn` | Database DSN (required) |
| `database.max_open_conns`, `max_idle_conns` | Connection pool limits per instance |
| `database.conn_max_lifetime` | Max connection lifetime in ms (`> 0`) |
| `database.log_enabled` | SQL logging switch: `"on"` or `"off"` (defaults to `"on"`) |
| `redis.address`, `username`, `password`, `db`, `key_prefix` | Redis connection settings (`address` required) |
| `jwt.issuer`, `access_ttl`, `refresh_ttl` | JWT issuer and lifetimes in ms (`refresh_ttl` must be `604800000`) |
| `security.trusted_proxies` | Optional canonical proxy CIDRs; omitted or empty trusts reverse proxies |
| `rate_limit.{admin,auth,runtime,login}` | Optional `{rate, burst, window}` quotas (ms); zero values use built-in defaults |
| `object_storage.s3.endpoint` | Backend-reachable S3 `host[:port]` without scheme/path (required) |
| `object_storage.s3.upload_endpoint` | Optional browser-facing S3 origin; defaults to `endpoint` + `use_ssl` |
| `object_storage.s3.region`, `bucket`, `access_key`, `secret_key` | S3 bucket and credentials |
| `object_storage.s3.use_ssl` | `"on"` or `"off"` (empty defaults to `"off"`) |
| `object_storage.s3.public_base_url` | Public HTTP/HTTPS CDN or bucket base URL for published assets (required) |
| `log.level` | `DEBUG`, `INFO`, `WARNING`, or `ERROR` (default `INFO`, JSON `slog` output) |

## Multi-Instance Consistency

All stateless backend instances must share the same database, Redis deployment (`key_prefix`), `jwt.*` settings, and S3 bucket. JWT signing keys and the API-key HMAC pepper are generated once on first boot and persisted in `application_secrets`.
