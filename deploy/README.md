# Docker Compose & S3 Setup

Configuration templates and deployment assets in this directory:

- `docker-compose.yml`: Full local stack (Kirby, PostgreSQL, Redis 7, and Silo / MinIO-compatible S3).
- `config.docker.yaml` & `docker.env.example`: Default container config with `KIRBY_*` placeholders.
- `config.compose.yaml`: Config template for Docker Compose.
- `config.example.yaml`: Production multi-instance config template.
- `config.local.example.yaml`: Local source-development config template.
- `s3-public-read-policy.json` & `s3-upload-lifecycle.json`: Example S3 bucket policy and 1-day upload cleanup rule.

## Quick Start with Compose

```sh
cp deploy/.env.example deploy/.env
cp deploy/config.compose.yaml deploy/config.compose.local.yaml
# Replace every CHANGE_ME value in both files and keep credentials consistent.
./scripts/compose-up.sh
```

- Container ports `8080` (HTTP) and `9090` (gRPC) map to host ports `8000` and `9000` by default.
- Open `http://localhost:8000/#/setup` to create the first administrator.
- Stop anytime with `./scripts/compose-down.sh`.

## S3 Bucket Policies

Kirby uploads temporary browser files under `uploads/` and publishes immutable assets under `environments/`. Never grant public read access to `uploads/`.

Set `object_storage.s3.public_base_url` to your public CDN or bucket base URL (required), and set `upload_endpoint` when the browser-facing S3 origin differs from the backend `endpoint` (e.g. `http://127.0.0.1:19000` locally or `https://s3.example.com` in production). Configure bucket CORS to allow `POST` from your web console origin.

For a bucket named `kirby` (update the ARN in the JSON file if using another name):

```sh
# Public read on environments/* only
aws s3api put-bucket-policy \
  --bucket kirby \
  --policy file://deploy/s3-public-read-policy.json

# Expire abandoned temporary uploads after 1 day
aws s3api put-bucket-lifecycle-configuration \
  --bucket kirby \
  --lifecycle-configuration file://deploy/s3-upload-lifecycle.json
```

For MinIO or other S3-compatible services, pass `--endpoint-url`.
