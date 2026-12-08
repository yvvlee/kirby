# Deployment

## Production requirements

Use MySQL 8.4 or PostgreSQL, Redis 7, S3-compatible object storage, and a TLS
ingress. The backend is stateless. Run one or more identical backend instances
behind the ingress. All deployment modes use S3-compatible object storage.

The repository publishes one pinned Kirby image. Its final `scratch` stage
contains the Go binary and built React assets. Each container runs one Go
process as user `65532:65532`.

## Image configuration and ports

The image includes `deploy/config.docker.yaml` at `/etc/kirby/config.yaml`.
No configuration mount is required. Copy `deploy/docker.env.example` to a
private env file and supply your database DSN, Redis settings, and prepared
S3 bucket credentials:

```sh
docker run --env-file /path/to/kirby.env -p 8080:8080 -p 9090:9090 mshadow/kirby:latest
```

`KIRBY_DB_DSN`, `KIRBY_S3_ACCESS_KEY`, and `KIRBY_S3_SECRET_KEY` are required.
HTTP and gRPC default to 8080 and 9090. Changing `KIRBY_HTTP_PORT` or
`KIRBY_GRPC_PORT` also requires matching container port mappings and explicit
healthcheck endpoints. Other environment variables are listed in
`deploy/docker.env.example`.

For custom YAML, mount a file at `/etc/kirby/config.yaml`, or override
`KIRBY_CONFIG_PATH` to its container path. The file must be readable by
container user `65532:65532`. The included Compose stack continues to mount
its own YAML; its existing port variables select host ports.

Both configuration templates use container ports `8080` for HTTP and `9090`
for gRPC, matching the image and the default `healthcheck` command. For a
standalone container, publish `8080:8080` and `9090:9090`, or route the ingress
to those container ports. HTTP includes the web application, API, and S3 proxy.

The Compose example intentionally publishes host ports `8000:8080` and
`9000:9090`. Uploads use the browser's current origin and completed asset URLs
default to that public address. Changing the public domain or mapped host ports
does not require editing S3 configuration.

## S3 prerequisites

Prepare the S3 bucket before starting Kirby. The application checks that it
exists and fails startup when it is missing or inaccessible. It does not create
the bucket, set access policies, configure CORS, or install lifecycle rules.

Grant the configured S3 account permission to check the bucket and read, write,
inspect, and delete its upload and published objects. Published
`environments/` objects must allow anonymous reads, while `uploads/` stays
private. Apply the public-read policy and temporary-upload cleanup rule using
the instructions in [deploy/README.md](../deploy/README.md). Change policy
resources when the bucket is not named `kirby`.

Use `object_storage.s3.endpoint` for the address reachable from the container
and `use_ssl` for that connection's TLS setting. Uploads go directly to S3.
When the internal endpoint is not browser-accessible, set `upload_endpoint`
to the external S3 origin (for example `https://s3.example.com`). Configure S3
CORS to allow the web application's origin and POST requests. Set `region` to
the bucket region. The upload endpoint must point to the same bucket/storage.
Keep `/<bucket>` routed to Kirby for the default resource-read proxy.

Completed asset URLs default to the public request's origin plus
`/<bucket>/<object-key>`. Proxy forwarding headers provide the original public
scheme and host. There is no public-domain setting required for this path.
For an independent CDN or resource domain, optionally set
`object_storage.s3.public_base_url` to its full base URL, such as
`https://cdn.example.com/kirby`. Leave it absent or empty to use the default.

## Database initialization

Create an empty database and start Kirby. It creates the model tables from
embedded SQL and initializes system settings with self-registration disabled. It also generates
and stores the JWT signing key and API-key pepper in `application_secrets`.
Each application startup loads those shared values into memory; no key or
origin allowlist needs to be entered in the configuration. The configured
`database.driver` selects `mysql` or `pgsql`.

A new database has no built-in administrator or default password. After the
service starts, open `/setup` from the web application. Enter a username,
nickname, email, and a password of 8–32 visible ASCII bytes using at least two of letters, digits, and symbols to create the first
system administrator, then continue to `/login`. The deployer should complete
this first setup through a controlled network or ingress before opening access
to other users.

The shared `application_secrets.admin_initialized` flag permanently records
completion. Deleting every system administrator does not reopen `/setup`.
Initial administrators must be created through `/setup`.

Initialization only runs when the database has no application tables.
`deploy/schema.sql` is a schema reference, not a complete initialization method:
the application generates persistent signing keys in its initialization
transaction. Start the server against the empty database instead of importing
that SQL manually.

To reset an existing administrator's password:

```sh
KIRBY_CONFIG_PATH=/etc/kirby/config.yaml kirby reset-admin-password --username admin
```

The command generates a 24-character random password, stores its hash, revokes
refresh sessions, and prints the password to stdout only after the transaction
commits. It does not create accounts, grant administrator privileges, enable
disabled accounts, or reopen setup. Existing access tokens expire normally.

## Compose example

The included Compose stack is a local deployment example with MySQL, Redis,
MinIO, and one Kirby container. The Kirby process serves the React application,
HTTP APIs, runtime gRPC, and the same-origin object-storage path.

The MinIO-compatible object store uses the community-maintained
[PGSTY Silo](https://github.com/pgsty/silo) image. Compose and CI pin
`RELEASE.2026-11-12T00-00-00Z` and its multi-platform image digest
`sha256:c20d112390b9a9ce8c11b8af95ad35bcaa62f4759663c09c936cd8d2b511f329`.
The image supports Linux AMD64 and ARM64 and bundles `mcli` for bucket
initialization. No local object-store image build is required. The Compose
service names and `MINIO_*` settings remain unchanged.

```sh
cp deploy/.env.example deploy/.env
cp deploy/config.compose.yaml deploy/config.compose.local.yaml
```

Replace every `CHANGE_ME` value. Keep the values in `.env` and the YAML
consistent. Then start the dependencies:

```sh
docker compose --env-file deploy/.env --project-directory deploy \
  -f deploy/docker-compose.yml up -d mysql redis minio
docker compose --env-file deploy/.env --project-directory deploy \
  -f deploy/docker-compose.yml --profile init run --rm minio-init
```

Start all services:

```sh
scripts/compose-up.sh
scripts/compose-status.sh
```

The default HTTP address is `http://localhost:8000`. Runtime gRPC is exposed at
`localhost:9000`. Open `http://localhost:8000/#/setup` to create the first
system administrator unless the CLI already created one.

## Ingress

Terminate HTTPS at the public ingress. Kirby accepts proxy forwarding headers
by default, so no proxy address list is required. Route:

- all HTTP paths to the Kirby HTTP listener without rewriting them;
- the runtime gRPC port to the Kirby gRPC listener.

Kirby serves `/`, removes the public `/api` prefix internally, and forwards the
configured S3 bucket path to object storage while preserving the public Host.
Preserve `Host`, the client address, `X-Request-ID`, and gRPC metadata. Set the
ingress request body limit to at least 64 MiB if uploads use the included
limits. Keep the web application and management API on the same public origin.
The proxy must overwrite forwarding headers supplied by clients, preserve the
original Host, and send `X-Forwarded-Proto` and `X-Forwarded-For`. It may also
send `X-Forwarded-Host`. Kirby still compares browser origins against the public
request address. Optionally set `security.trusted_proxies` to explicit CIDRs to
restrict trusted peers, or `[]` to ignore forwarding headers.

## Shared installation data

Deploy Kirby instances with the same configuration, shared database, and image
version. Include the `application_secrets` record in database backups and
preserve it when restoring the installation.

The Docker image defaults to `KIRBY_CONFIG_PATH=/etc/kirby/config.yaml`.
Override it with `docker run -e KIRBY_CONFIG_PATH=/custom/config.yaml` and mount
your configuration at that container path. For the included Compose stack,
`KIRBY_HOST_CONFIG_PATH` in `deploy/.env` selects the host file mounted at the
default container path.
