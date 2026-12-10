# Configuration

Kirby loads its configuration through the Kratos config framework. Set
`KIRBY_CONFIG_PATH` to the local configuration file path. Without it, startup
fails with a configuration-file error. CLI configuration-path flags are not supported.
Duration fields
(`*.timeout`, `conn_max_lifetime`, `jwt.*_ttl`) are plain integers in
milliseconds. Missing required values fail startup during validation.

Timestamps are written in the process local time zone. Deployments that need
a specific zone set the `TZ`/`TIMEZONE` environment variable and keep the
MySQL DSN `loc` parameter (or the PostgreSQL session time zone) consistent
with it so MySQL and PostgreSQL store the same wall clock.

Docker defaults to the bundled `/etc/kirby/config.yaml` and sets
`KIRBY_CONFIG_PATH` to that path. For custom files, start from
`deploy/config.example.yaml` for production or
`deploy/config.compose.yaml` for the included Compose stack.
Both templates listen on container ports `8080` (HTTP) and `9090` (gRPC).
Compose maps these to host ports `8000` and `9000` by default.
HTTP and gRPC ports must differ. All deployments require Redis and S3-compatible
storage; there is no `mode` setting or in-memory cache backend.
Logs always use the production JSON format; `app.env` is not supported.

## Fields

| Field | Meaning |
|---|---|
| `http.port` | Integer HTTP port (1–65535), listening on all interfaces |
| `http.timeout` | Whole HTTP request timeout in milliseconds; must cover S3 completion copies |
| `grpc.port` | Integer gRPC port (1–65535), listening on all interfaces |
| `grpc.timeout` | Runtime gRPC request timeout in milliseconds |
| `database.driver` | `mysql` or `pgsql` |
| `database.dsn` | DSN for the selected database driver |
| `database.max_open_conns` | Maximum database connections per backend process |
| `database.max_idle_conns` | Idle connections per backend process |
| `database.conn_max_lifetime` | Maximum connection lifetime in milliseconds |
| `redis.*` | Redis endpoint, credentials, database, and deployment-specific key prefix |
| `jwt.issuer` | Expected JWT issuer |
| `jwt.access_ttl` | Access-token lifetime in milliseconds; must be `900000` (15 minutes) |
| `jwt.refresh_ttl` | Must be `604800000` milliseconds (7 days) in the current server |
| `security.trusted_proxies` | Optional canonical proxy CIDRs; omitted/null trusts all, `[]` ignores forwarding headers |
| `object_storage.driver` | `s3` |
| `object_storage.s3.endpoint` | Private server-to-S3 host and optional port, without scheme |
| `object_storage.s3.upload_endpoint` | Optional browser-facing S3 origin; defaults to `endpoint` and `use_ssl` |
| `object_storage.s3.public_base_url` | Optional CDN/resource base URL; omitted or empty uses the current public request origin and bucket path |
| `log.level` | Case-insensitive `DEBUG`, `WARNING`, or `ERROR`; other values use `INFO` |

## Shared values

All production backend instances must use identical values for:

- the selected relational database;
- the Redis deployment and key prefix;
- `jwt.issuer` and token lifetimes;
- the S3 bucket and credentials.

JWT signing keys and the API-key pepper are generated with secure randomness
when the database is initialized. They are persisted in the singleton
`application_secrets` record and loaded into memory at startup. Restarting a
server or adding instances reuses the same values. Do not delete or regenerate
this record: replacing the JWT key invalidates access tokens, and replacing the
pepper invalidates every project API key.

The web application and management API use the same origin. Browser requests
are checked against the request's public scheme, host, and port, so an origin
allowlist is not needed. Nginx and Ingress are supported by default without
listing proxy addresses. The proxy must overwrite incoming forwarding headers,
preserve the original Host, and send `X-Forwarded-Proto` and `X-Forwarded-For`.
It may also send `X-Forwarded-Host`.

`security.trusted_proxies` is optional. Omitted or null values trust both IPv4
and IPv6 proxies. Set explicit canonical CIDRs to restrict that behavior, or
set `[]` for direct connections that must ignore forwarding headers.

## Connection sizing

Database limits apply per process. Multiply `max_open_conns` by the maximum number
of backend instances and leave capacity for administrative and backup clients.
Use a distinct Redis `key_prefix` for each deployment that shares a Redis
database.

## S3 addresses

`object_storage.s3.endpoint` is the S3 address reachable by the backend;
`use_ssl` selects TLS for that connection. Uploads go directly from the browser
to S3 using a signed POST policy. If the backend endpoint is not accessible to
browsers, set `object_storage.s3.upload_endpoint` to the external S3 origin,
for example `https://s3.example.com` (no bucket, path, or trailing slash).
When omitted, uploads use `endpoint` and `use_ssl`. Both endpoints must address
the same storage service and bucket. Set `region` to the bucket's region.
Docker supports this option through `KIRBY_S3_UPLOAD_ENDPOINT`.

Allow the application's exact origin and POST requests in the S3 bucket's
CORS configuration. HTTPS pages require an HTTPS upload endpoint. The browser
sends signed form fields and the file, without Kirby cookies or authorization.

Completed asset URLs default to absolute URLs built from the public request's
scheme, host, and port plus `/<bucket>/<object-key>`. Trusted proxy forwarding
headers supply the external address when Nginx or Ingress terminates TLS.
Changing the public domain or mapped host port does not require editing S3
address settings.

`object_storage.s3.public_base_url` is optional. Leave it absent or empty for
the default behavior. Set it to a full resource base URL, for example
`https://cdn.example.com/kirby`, only when completed assets should use a CDN or
another resource domain. Upload addresses are independent of this resource URL.

The bucket must already exist. Apply `deploy/s3-public-read-policy.json` and
`deploy/s3-upload-lifecycle.json` as described in `deploy/README.md`.
Kirby does not create buckets or configure policies or lifecycle rules.


## Docker environment injection

The image bundles `deploy/config.docker.yaml`. Kratos reads environment
variables with the `KIRBY_` prefix and strips that prefix before resolving
placeholders: `KIRBY_HTTP_PORT=8081` resolves `${HTTP_PORT:8080}` to 8081.
Defaults apply when a variable is absent; an explicitly empty required value
fails validation. Integer and boolean fields are converted after resolution;
passwords and keys remain strings, including numeric values with leading zeros.

See `deploy/docker.env.example` for all supported port, database, Redis, and
S3 variables. These variables populate placeholders in the bundled file;
they do not overwrite literal values in a mounted custom YAML file.


| Environment variable | YAML field | Default |
|---|---|---|
| `KIRBY_HTTP_PORT` | `http.port` | `8080` |
| `KIRBY_GRPC_PORT` | `grpc.port` | `9090` |
| `KIRBY_DB_DRIVER` | `database.driver` | `mysql` |
| `KIRBY_DB_DSN` | `database.dsn` | Required |
| `KIRBY_DB_MAX_OPEN_CONNS` | `database.max_open_conns` | `50` |
| `KIRBY_DB_MAX_IDLE_CONNS` | `database.max_idle_conns` | `10` |
| `KIRBY_DB_CONN_MAX_LIFETIME` | `database.conn_max_lifetime` | `300000` ms |
| `KIRBY_REDIS_ADDRESS` | `redis.address` | `redis:6379` |
| `KIRBY_REDIS_USERNAME` | `redis.username` | Empty |
| `KIRBY_REDIS_PASSWORD` | `redis.password` | Empty |
| `KIRBY_REDIS_DB` | `redis.db` | `0` |
| `KIRBY_REDIS_KEY_PREFIX` | `redis.key_prefix` | `kirby:` |
| `KIRBY_S3_ENDPOINT` | `object_storage.s3.endpoint` | `minio:9000` |
| `KIRBY_S3_UPLOAD_ENDPOINT` | `object_storage.s3.upload_endpoint` | Empty (uses `endpoint` and `use_ssl`) |
| `KIRBY_S3_REGION` | `object_storage.s3.region` | `us-east-1` |
| `KIRBY_S3_BUCKET` | `object_storage.s3.bucket` | `kirby` |
| `KIRBY_S3_ACCESS_KEY` | `object_storage.s3.access_key` | Required |
| `KIRBY_S3_SECRET_KEY` | `object_storage.s3.secret_key` | Required |
| `KIRBY_S3_USE_SSL` | `object_storage.s3.use_ssl` | `off` (`on` / `off`) |
| `KIRBY_S3_PUBLIC_BASE_URL` | `object_storage.s3.public_base_url` | Empty |

`KIRBY_CONFIG_PATH` selects the YAML file itself. For a mounted file, the path
is inside the container. `KIRBY_HOST_CONFIG_PATH` is only a Compose variable
selecting the host file to mount.

The included Compose stack mounts `config.compose.local.yaml`, so edit that
file for application settings. In `deploy/.env`, `KIRBY_HTTP_PORT` and
`KIRBY_GRPC_PORT` select **host** ports; in `docker run --env-file` they select
application listener ports through the bundled placeholders. Do not use
`deploy/.env.example` as the standalone image env file; use
`deploy/docker.env.example`.
