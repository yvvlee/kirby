# Contributing

Thank you for your interest in contributing to Kirby.

## Development Workflow

1. Fork the repository and create a focused branch.
2. Make your changes with unit tests covering the new or changed behavior.
3. If you modify `.proto` files, model structs, repository interfaces, or Wire providers, regenerate code:
   ```sh
   make -C server generate
   ```
4. Run the local verification suite from the repository root:
   ```sh
   make ci
   ```
5. Update relevant documentation when configuration, APIs, or workflows change.

## Code Generation

Go build tools (`buf`, `protoc-gen-*`, `lormgen`, `mockgen`, `wire`, `golangci-lint`, `actionlint`) are pinned via `tool` directives in `server/go.mod`. No global installations are required.

- `server/proto/`: shared protobuf definitions (`common`, `errs`).
- `server/api/`: public HTTP/gRPC contracts (`admin`, `runtime`).
- `server/internal/conf/conf.proto`: server configuration schema.

Never edit generated `*.pb*.go`, `*_lorm_gen.go`, `*_mock_gen*.go`, or `*wire_gen*.go` files manually; always regenerate them with `make -C server generate`.

## Testing Expectations

- **Backend**: Add package tests and verify `make -C server lint` and `make -C server test-race`.
- **Frontend**: Add Vitest coverage and verify `npm run lint`, `npm run test -- --run`, and `npm run build` in `web/`. Run `npm run check:i18n` whenever UI copy changes.

## Commit Style

Use concise, imperative commit messages with an optional scope, for example:
- `fix(runtime): invalidate config cache on publish`
- `feat(conf): define server config in protobuf`

Never commit credentials, local `.local/` configs, or build artifacts.

## Releasing

Publishing a GitHub Release on a semantic-version tag (`vX.Y.Z`) triggers `.github/workflows/release.yml`, which runs `make ci`, builds and pushes multi-platform (`linux/amd64`, `linux/arm64`) images to `yvvlee/kirby`, attaches BuildKit SBOM attestations, and signs manifests with GitHub OIDC.
