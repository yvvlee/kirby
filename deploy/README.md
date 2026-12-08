# Deployment

Example configuration files, SQL schema references, and deployment scripts live here:
- `config.docker.yaml`: Default image configuration with Kratos environment placeholders.
- `docker.env.example`: Environment variables for running the image without a configuration mount.
- `config.example.yaml`: Production multi-instance configuration template (Redis and S3 object storage).
- `config.compose.yaml`: Docker Compose deployment template.
- `config.local.example.yaml`: Single-process local development template (S3-compatible storage).
- `docker-compose.yml`: Local full-stack Compose definition (Kirby, MySQL, Redis, Silo / MinIO-compatible storage).

## Before starting the image

The application listens on container ports `8080` (HTTP) and `9090` (gRPC).
The image includes a default configuration; use `--env-file` with values from
`docker.env.example`. You can also mount a custom file at
`/etc/kirby/config.yaml`. Compose publishes
those listeners on host ports `8000` and `9000` by default.

S3 must be prepared separately. Create the configured bucket before starting
Kirby and grant its account permission to check the bucket and read, write,
inspect, and delete objects. Kirby checks the bucket at startup but does not
create it or configure bucket policies, lifecycle rules, or CORS.

Apply the policies below before using uploads and published resource links.
Bucket credentials alone are not sufficient. The temporary-upload lifecycle
rule removes abandoned upload objects after one day.

Set `endpoint` and `use_ssl` for backend S3 access. Uploads go directly from
the browser to S3. Set `upload_endpoint` to a browser-accessible S3 origin when
it differs from the internal endpoint, such as `http://127.0.0.1:19000` locally
or `https://s3.example.com` in production. Do not include a bucket or path.
Set `region` to the bucket's region. Docker exposes `KIRBY_S3_UPLOAD_ENDPOINT`.

The Compose example publishes S3 on loopback port 19000. Its Silo CORS origin
is controlled by `MINIO_API_CORS_ALLOW_ORIGIN` (default `http://127.0.0.1:8000`).
Update this origin when changing the application's address. For remote users,
expose S3 through an HTTPS endpoint and use that address as `upload_endpoint`.
For other S3 providers, configure bucket CORS to allow the application's origin
and POST requests. Kirby does not configure CORS automatically.

Completed resource URLs default to Kirby's read proxy. Optionally set
`public_base_url` to a CDN/resource base URL. This does not affect uploads.

## First administrator

An empty database is initialized automatically with tables, signing keys,
and system settings. Self-registration is disabled by default. No default account or password is created. After the
first start, open `/setup` through a controlled network or ingress and create
the system administrator with a username, nickname, email, and password of at
least 12 bytes. Continue to `/login` after setup completes.

The database records setup completion permanently; removing all administrators
does not reopen it. Use `reset-admin-password --username <name>` to reset an
existing administrator password. The new random password is printed after saving.

## S3 upload isolation and cleanup

Kirby uploads browser data only under the private `uploads/` prefix. The server
validates it and conditionally publishes an immutable object under
`environments/`. Never grant public read access or a public ACL to `uploads/`.

The example policies assume the bucket is named `kirby`. Change both the CLI
bucket argument and policy ARN when using another bucket.

The AWS CLI commands below use the account and region selected by your CLI
configuration. For MinIO or another S3-compatible provider, also pass its
`--endpoint-url` so the commands target that service.

Apply the public-read policy, which permits reads only below `environments/`:

```sh
aws s3api put-bucket-policy \
  --bucket kirby \
  --policy file://deploy/s3-public-read-policy.json
```

Apply the one-day cleanup rule for abandoned temporary uploads:

```sh
aws s3api put-bucket-lifecycle-configuration \
  --bucket kirby \
  --lifecycle-configuration file://deploy/s3-upload-lifecycle.json
```

`put-bucket-lifecycle-configuration` replaces the existing lifecycle document.
Merge the `expire-kirby-temporary-uploads` rule into the current document first
when the bucket already has lifecycle rules. Verify both controls after changes:

```sh
aws s3api get-bucket-policy --bucket kirby
aws s3api get-bucket-lifecycle-configuration --bucket kirby
```

Completing an S3 upload streams at most 64 MiB from the private upload key to
the immutable public key. Measure this path in the deployment network. Set
`http.timeout` above the observed worst-case copy time. The example uses two
minutes; do not reduce it to a value that truncates valid uploads.

The Docker image defaults to `KIRBY_CONFIG_PATH=/etc/kirby/config.yaml`.
Override it with `docker run -e KIRBY_CONFIG_PATH=/custom/config.yaml` and mount
your configuration at that container path. For the included Compose stack,
`KIRBY_HOST_CONFIG_PATH` in `deploy/.env` selects the host file mounted at the
default container path.
