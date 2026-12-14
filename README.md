# Kirby

<p align="center">
  <strong>A schema-driven configuration platform — engineers define models, operators edit forms, services read JSON.</strong>
</p>

<p align="center">
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-MIT-blue.svg" alt="License"></a>
  <a href="https://golang.org"><img src="https://img.shields.io/badge/Go-1.27+-00ADD8.svg" alt="Go Version"></a>
  <a href="https://react.dev"><img src="https://img.shields.io/badge/React-19-61DAFB.svg" alt="React 19"></a>
  <a href="https://hub.docker.com/r/yvvlee/kirby"><img src="https://img.shields.io/badge/Docker-yvvlee%2Fkirby-2496ED.svg" alt="Docker Image"></a>
</p>

<p align="center">
  <b>English</b> | <a href="README.zh-CN.md">简体中文</a>
</p>

---

## Why Kirby?

Operational and business configurations (campaign rules, feature combinations, UI banners, pricing tiers) are frequently updated by product managers and operators rather than engineers. Common approaches involve a trade-off:

- **Raw JSON in a generic config center**: Hard for non-engineers to edit safely, field meanings depend on external docs, and typos or invalid values can break production.
- **Custom admin CRUD pages for every feature**: Engineers repeatedly build tables, APIs, and forms just to expose new business settings.

Kirby addresses this with a schema-driven workflow:

1. **Engineers define the model**: Model nested structures (`Structure`), enums (`Enum`), types, constraints, and field descriptions once.
2. **Kirby generates the form**: Renders the schema into a validated form (nested objects, arrays, dropdowns, asset uploads) for day-to-day editing.
3. **Safe delivery at runtime**: Review read-only form and config-value JSON diffs, manage per-environment permissions, and publish or roll back atomically—while services consume validated JSON over HTTP or gRPC.

### Built-in Governance & Runtime

- **Project & Environment Isolation**: `Project -> Environment -> Configuration` hierarchy with project roles (`Owner`, `Maintainer`, `Member`, `Guest`) and per-environment permissions (`Read`, `Write`, `Publish`, `Manage API Keys`).
- **Snapshots & Cross-Environment Reuse**: Draft/published separation, versioned snapshots, import/export across environments, and atomic rollback.
- **Dual-Protocol Runtime**: HTTP and gRPC read APIs backed by two-level Redis caching and authenticated via environment-scoped API keys.
- **Container Deployment**: Single stateless `scratch` Docker image with automatic schema initialization for PostgreSQL and MySQL.

## Quick Start

### Option 1: Docker Compose

Run the full local stack (Kirby, PostgreSQL, Redis, and MinIO-compatible storage):

```sh
git clone https://github.com/yvvlee/kirby.git && cd kirby
cp deploy/.env.example deploy/.env
cp deploy/config.compose.yaml deploy/config.compose.local.yaml
# Replace every CHANGE_ME value in both files and keep credentials consistent.
./scripts/compose-up.sh
```

- Open `http://localhost:8000/#/setup` to create the initial system administrator.
- Stop the stack anytime with `./scripts/compose-down.sh`.

For an existing database, Redis, and S3 service, run the Docker image directly with `--env-file` (see [`deploy/docker.env.example`](deploy/docker.env.example)):

```sh
docker run --env-file /path/to/kirby.env -p 8080:8080 -p 9090:9090 yvvlee/kirby:latest
```

### Option 2: Local Development from Source

**Prerequisites**: Go 1.27+, Node.js 24+, and running PostgreSQL (or MySQL 8.4), Redis 7, and S3-compatible storage with a prepared bucket.

```sh
mkdir -p .local
cp deploy/config.local.example.yaml .local/config.yaml
# Update object_storage.s3 and database/redis settings in .local/config.yaml.

# Terminal 1: Start Go backend (auto-initializes tables on an empty database)
cd server && make dev

# Terminal 2: Start React dev server
cd web && npm ci && KIRBY_DEV_API_TARGET=http://127.0.0.1:8080 npm run dev
```

Open `http://localhost:15173/#/setup` to complete initial setup.

## Runtime API Usage

Create an environment API key in the web console, then fetch published configurations:

```sh
# HTTP
curl -H "X-Kirby-API-Key: YOUR_API_KEY" \
  "http://127.0.0.1:8080/api/v1/config?key=AppConfig"

# gRPC
grpcurl -plaintext \
  -H "x-kirby-api-key: YOUR_API_KEY" \
  -d '{"key":"AppConfig"}' \
  127.0.0.1:9090 kirby.runtime.v1.Api/Config
```

> Each API key is bound to one project and environment, so clients only specify the configuration `key`.

## Documentation

| Document | Description |
|---|---|
| [Deployment](docs/deployment.md) | Docker deployment, env vars, health checks, and recovery |
| [Configuration](docs/configuration.md) | YAML config reference |
| [Docker Compose](deploy/README.md) | Compose stack and S3 bucket setup |
| [Authorization](docs/authorization.md) | Roles and environment permissions |
| [Development](docs/development.md) | Local dev, codegen, and tests |
| [Architecture](docs/architecture.md) | System design and backend layout |
| [Security](docs/security.md) | Auth, API keys, and rate limits |

## Contributing

Contributions are welcome! See [CONTRIBUTING.md](CONTRIBUTING.md) and the [Development Guide](docs/development.md).

## License

Kirby is released under the [MIT License](LICENSE). Third-party notices are listed in [NOTICE](NOTICE).
