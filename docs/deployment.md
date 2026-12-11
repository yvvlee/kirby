# Deployment & Operations

## Prerequisites

- **Database**: MySQL 8.4 or PostgreSQL
- **Cache**: Redis 7+
- **Object Storage**: Pre-created S3-compatible bucket (public read on `environments/*` only, 1-day lifecycle rule on `uploads/`, CORS allowing `POST` from your web origin; see [`deploy/README.md`](../deploy/README.md))
- **Ingress**: TLS-terminating reverse proxy forwarding `Host`, `X-Forwarded-Proto`, and `X-Forwarded-For`

Kirby runs as a stateless `scratch` container (`65532:65532`) listening on `8080` (HTTP + Web UI) and `9090` (gRPC).

## Running the Container

The image bundles [`deploy/config.docker.yaml`](../deploy/config.docker.yaml) at `/etc/kirby/config.yaml`. Pass environment variables via `--env-file` (see [`deploy/docker.env.example`](../deploy/docker.env.example)):

```sh
docker run --env-file /path/to/kirby.env -p 8080:8080 -p 9090:9090 yvvlee/kirby:latest
```

### Environment Variable Overrides

| Variable | Config Field | Default | Required |
|---|---|---|:---:|
| `KIRBY_HTTP_PORT` | `http.port` | `8080` | |
| `KIRBY_HTTP_TIMEOUT` | `http.timeout` | `120000` (ms) | |
| `KIRBY_GRPC_PORT` | `grpc.port` | `9090` | |
| `KIRBY_GRPC_TIMEOUT` | `grpc.timeout` | `10000` (ms) | |
| `KIRBY_DB_DRIVER` | `database.driver` | `mysql` (`mysql` / `pgsql`) | |
| `KIRBY_DB_DSN` | `database.dsn` | — | Yes |
| `KIRBY_DB_MAX_OPEN_CONNS` | `database.max_open_conns` | `50` | |
| `KIRBY_DB_MAX_IDLE_CONNS` | `database.max_idle_conns` | `10` | |
| `KIRBY_DB_CONN_MAX_LIFETIME` | `database.conn_max_lifetime` | `300000` (ms) | |
| `KIRBY_DB_LOG_ENABLED` | `database.log_enabled` | `on` (`on` / `off`) | |
| `KIRBY_REDIS_ADDRESS` | `redis.address` | `redis:6379` | |
| `KIRBY_REDIS_USERNAME` | `redis.username` | `""` | |
| `KIRBY_REDIS_PASSWORD` | `redis.password` | `""` | |
| `KIRBY_REDIS_DB` | `redis.db` | `0` | |
| `KIRBY_REDIS_KEY_PREFIX` | `redis.key_prefix` | `kirby:` | |
| `KIRBY_JWT_ISSUER` | `jwt.issuer` | `kirby` | |
| `KIRBY_JWT_ACCESS_TTL` | `jwt.access_ttl` | `900000` (ms) | |
| `KIRBY_S3_ENDPOINT` | `object_storage.s3.endpoint` | `minio:9000` | |
| `KIRBY_S3_UPLOAD_ENDPOINT` | `object_storage.s3.upload_endpoint` | `""` (uses `endpoint` + `use_ssl`) | |
| `KIRBY_S3_REGION` | `object_storage.s3.region` | `us-east-1` | |
| `KIRBY_S3_BUCKET` | `object_storage.s3.bucket` | `kirby` | |
| `KIRBY_S3_ACCESS_KEY` | `object_storage.s3.access_key` | — | Yes |
| `KIRBY_S3_SECRET_KEY` | `object_storage.s3.secret_key` | — | Yes |
| `KIRBY_S3_USE_SSL` | `object_storage.s3.use_ssl` | `off` (`on` / `off`) | |
| `KIRBY_S3_PUBLIC_BASE_URL` | `object_storage.s3.public_base_url` | — | Yes |
| `KIRBY_LOG_LEVEL` | `log.level` | `info` | |

To modify any other setting (such as `security.trusted_proxies` or `rate_limit.*`), mount a custom YAML file at `/etc/kirby/config.yaml` (readable by `65532:65532`) or point `KIRBY_CONFIG_PATH` to it. See [Configuration](configuration.md) for the full schema.

## First-Boot Setup & Admin Recovery

1. Start Kirby against an empty database; tables, system settings, and `application_secrets` are initialized automatically.
2. Open `/#/setup` over a controlled network to create the first system administrator (permanently closes once completed).
3. Reset an existing administrator password:
   ```sh
   KIRBY_CONFIG_PATH=/etc/kirby/config.yaml kirby reset-admin-password --username admin
   ```
   The new random password is logged at `INFO` level after commit.

## Health Checks & Backup

- **Probes**: `GET /healthz`, `GET /readyz`, gRPC health service on `9090`, or `kirby healthcheck --http-endpoint http://127.0.0.1:8080/readyz --grpc-address 127.0.0.1:9090`.
- **Backup / Restore**: Back up the full database (including `application_secrets`) and S3 bucket together at a consistent point. Redis is ephemeral and does not require backup.
