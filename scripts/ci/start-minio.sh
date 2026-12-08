#!/bin/sh
set -eu

repo_dir=$(CDPATH='' cd -- "$(dirname -- "$0")/../.." && pwd)
minio_image='docker.io/pgsty/silo:RELEASE.2026-11-12T00-00-00Z@sha256:c20d112390b9a9ce8c11b8af95ad35bcaa62f4759663c09c936cd8d2b511f329'

container_name=${KIRBY_TEST_S3_CONTAINER:-kirby-ci-minio}
port=${KIRBY_TEST_S3_PORT:-9000}

docker pull "$minio_image"

docker run -d --name "$container_name" --publish "127.0.0.1:$port:9000" \
  -e MINIO_API_CORS_ALLOW_ORIGIN="*" \
  -e MINIO_ROOT_USER=kirby-ci-minio \
  -e MINIO_ROOT_PASSWORD=kirby-ci-minio-password \
  "$minio_image" server /data --address :9000 >/dev/null

attempt=0
until curl -fsS "http://127.0.0.1:$port/minio/health/live" >/dev/null; do
  attempt=$((attempt + 1))
  if [ "$attempt" -ge 60 ]; then
    docker logs "$container_name" >&2
    exit 1
  fi
  sleep 1
done

docker run --rm --network "container:$container_name" --entrypoint /bin/sh \
  --volume "$repo_dir/deploy/s3-public-read-policy.json:/policies/public-read.json:ro" \
  --volume "$repo_dir/deploy/s3-upload-lifecycle.json:/policies/upload-lifecycle.json:ro" \
  "$minio_image" -ec '
  mcli alias set local http://127.0.0.1:9000 kirby-ci-minio kirby-ci-minio-password
  mcli mb --ignore-existing local/kirby
  mcli anonymous set-json /policies/public-read.json local/kirby
  mcli ilm import local/kirby < /policies/upload-lifecycle.json
'
echo "Silo is ready."
