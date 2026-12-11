# Security Design

The Go backend is the sole authentication and authorization boundary. Every management and runtime request is validated server-side.

## Authentication & Sessions

- **Passwords**: Hashed with `bcrypt` (`golang.org/x/crypto/bcrypt`). Plaintext passwords are never stored or logged.
- **Access Tokens**: Short-lived signed JWTs (`HS256` with explicit `kid` and `issuer`) carrying `user_id` and `session_id` only.
- **Refresh Tokens**: Cryptographically random tokens stored only as SHA-256 hashes, returned in JSON responses, and rotated on every `/auth/refresh`. Reusing a previously rotated token revokes the entire session.
- **Initial Setup**: No default admin credentials exist. `/#/setup` creates the first system administrator and permanently closes via `application_secrets.admin_initialized`.

## Runtime API Keys

- Each key is 32 random bytes encoded as 43 base64url characters, shown **once** at creation/rotation.
- Only an HMAC-SHA256 digest (keyed with the persisted `application_secrets` pepper) and a 4-character suffix are stored.
- Keys are bound to one `(project_id, environment_id)` scope.
- Runtime lookups cache `secretHash -> scope` in Redis for 1 minute; revoking or rotating a key deletes the cache entry immediately.
- Recommended zero-downtime rotation: create a second key -> deploy to clients -> revoke the old key.

## Uploads & Assets

- Server-generated UUID object keys encode environment and project scope (`uploads/` -> `environments/<env-id>/...`).
- Upload completion validates object size, MIME type, and scope before copying to the immutable `environments/` prefix.
- Published assets are served directly via `object_storage.s3.public_base_url` (CDN / public bucket); never store secrets in uploaded assets.

## Rate Limiting

- Distributed rate limits (admin, auth, login, runtime) are backed by Redis (`go-redis/redis_rate`) and configurable under `rate_limit.*`.
- Redis failures fail closed (reject the request) rather than bypassing rate limits.

## Operational Controls

- Terminate TLS at your ingress and isolate MySQL, Redis, and S3 on private networks.
- Protect `application_secrets` and database backups like signing keys.
- Optionally restrict trusted proxy CIDRs with `security.trusted_proxies`.

For vulnerability reporting, see [SECURITY.md](../SECURITY.md).
