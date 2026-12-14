# Contributing

Thank you for your interest in contributing to Kirby.

## Development Workflow

1. Fork the repository and create a focused branch.
2. Make your changes with unit tests covering the new or changed behavior.
3. If you modify `.proto` files, model structs, repository interfaces, or Wire providers, regenerate code:
   ```sh
   make -C server generate
   ```
   Never edit generated `*.pb*.go`, `*_lorm_gen.go`, `*mock_gen*.go`, or `*wire_gen*.go` files manually.
4. Run the local verification suite from the repository root:
   ```sh
   make ci
   ```
   Run `npm --prefix web run check:i18n` whenever UI copy changes. See [Development Guide](docs/development.md) for code generation details and individual backend/frontend commands.
5. Update relevant documentation when configuration, APIs, or workflows change.

## Commit Style

Use concise, imperative commit messages with an optional scope, for example:
- `fix(runtime): invalidate config cache on publish`
- `feat(conf): define server config in protobuf`

Never commit credentials, local `.local/` configs, or build artifacts.

## Releasing

Publishing a GitHub Release on a semantic-version tag (`vX.Y.Z`) triggers `.github/workflows/release.yml`, which runs `make ci`, builds and pushes multi-platform (`linux/amd64`, `linux/arm64`) images to `yvvlee/kirby`, attaches BuildKit SBOM attestations, and signs manifests with GitHub OIDC.
