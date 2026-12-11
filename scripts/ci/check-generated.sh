#!/bin/sh
set -eu

repo_dir=$(CDPATH='' cd -- "$(dirname -- "$0")/../.." && pwd)
# Generated Protobuf Go files must never become a tracked source dependency.
if [ -e "$repo_dir/.git" ] && git -C "$repo_dir" ls-files 'server/api/*.go' 'server/proto/*.go' 'server/internal/conf/*.pb*.go' | grep -q .; then
  echo "generated Protobuf Go output must not be tracked by Git" >&2
  exit 1
fi

work_dir=$(mktemp -d "${TMPDIR:-/tmp}/kirby-generated.XXXXXX")
trap 'rm -rf "$work_dir"' EXIT INT TERM

snapshot() {
  (
    cd "$repo_dir"
    find server/api server/proto -type f -name '*.go'
    find server/internal/conf -type f -name '*.pb*.go'
    find server/internal -type f \( -name '*_gen.go' -o -name '*_gen_test.go' \)
    printf '%s\n' server/cmd/kirby/wire_gen.go
  ) | LC_ALL=C sort | while IFS= read -r path; do
    (cd "$repo_dir" && shasum -a 256 "$path")
  done
}

# Generate from source first: Protobuf Go files are deliberately absent in a fresh checkout.
(cd "$repo_dir/server" && make generate)
# Compare consecutive generations to check determinism.
snapshot > "$work_dir/before"
(cd "$repo_dir/server" && make generate)
snapshot > "$work_dir/after"
if ! diff -u "$work_dir/before" "$work_dir/after"; then
  echo "generated protobuf, lorm, mockgen, or Wire source is not current" >&2
  exit 1
fi
echo "Generated source is current."
