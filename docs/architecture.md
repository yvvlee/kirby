# Architecture

## System Planes

Kirby separates administration and runtime traffic into two planes served by one stateless Go process:

- **Administration Plane (HTTP + React 19)**: Management UI and HTTP APIs (`server/api/admin`, HTTP-only) authenticated with short-lived access JWTs and rotating refresh tokens. Authorization is evaluated against project membership and per-environment permissions in the database.
- **Runtime Plane (HTTP + gRPC)**: Read-only delivery of published configurations (`server/api/runtime`, HTTP + gRPC) authenticated with environment-scoped API keys.

## State Ownership

| Component | Responsibility |
|---|---|
| Relational DB (MySQL 8.4 / PostgreSQL) | Authoritative store for configurations, snapshots, users, permissions, API keys, and audit logs; initialized automatically on an empty database from `server/internal/model/sql/` |
| Redis | Two-level runtime read cache and distributed rate-limit counters |
| S3-compatible storage | Private temporary uploads (`uploads/`) and immutable published assets (`environments/`) served via `public_base_url` |
| Kirby server | Stateless HTTP/gRPC server and static React bundle; no durable local state |

## Project & Environment Isolation

```text
Project
└── Environment
    ├── Configurations (unique key per environment)
    │   ├── Structures (JSON schemas)
    │   ├── Enums
    │   └── Snapshots (drafts & published versions)
    ├── Environment API Keys (bound to project_id + environment_id)
    └── Uploaded Assets (environments/<env-id>/...)
```

- **Scoped Keys**: Configurations have a unique index on `(environment_id, key)`, so different environments can reuse keys without collision. Runtime API keys bind to `(project_id, environment_id)`, so runtime clients only pass the configuration `key`.
- **Two-Level Runtime Cache**:
  1. `runtime:api-key:<secretHash> -> {EnvironmentID, ProjectID}` (1m TTL, invalidated on key rotate/revoke).
  2. `runtime:config:<envID>:<projectID>:<configKey> -> {Content, Version}` (24h TTL, invalidated on publish/unpublish/import).
  Cache hits require zero database queries.

## Backend Layering

- `server/proto/{common,errs}`: Shared protobuf models and Kratos business error reasons (`errs`).
- `server/api/{admin,runtime}`: Public HTTP and gRPC protobuf contracts.
- `server/internal/conf`: Protobuf-defined configuration (`conf.proto`), Kratos config loading, and validation.
- `server/internal/server`: HTTP/gRPC server setup, filters, and static web asset serving.
- `server/internal/middleware`: Auth, validation, logging, rate limiting, and `Selector` middleware builders.
- `server/internal/service`: Transport handlers mapping proto requests/replies to logic calls.
- `server/internal/logic`: Business workflows, authorization checks, transaction boundaries, and cache invalidation.
- `server/internal/repository`: Typed `lorm` repositories with scoped queries (no cross-repository calls).
- `server/internal/model`, `entity`, `converter`, `infra`, `auth`, `permission`: Domain models, schema validation, proto conversions, DB/Redis/S3 adapters, and Wire providers assembled in `server/cmd/kirby/wire.go`.
