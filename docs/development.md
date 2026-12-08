# Development

## Toolchain

CI uses Go 1.27.4, Node.js 24.19.0, and npm's committed lock file. Go tools
(including Buf, generators, linters, and security scanners) are declared in
`server/go.mod` with `tool` directives and verified by `server/go.sum`.
No system protoc installation or globally installed Go tools are required.

Install dependencies from the repository root:

```sh
make dependencies
make -C server lint-tools
```

Run the backend and frontend locally as described in the root README. Local
browser testing uses one backend process, the existing MySQL and Redis
containers, and Vite through `npm run dev`.

## Common checks

```sh
make lint
make test-race
make build
make schema-check
make license-check
make security-check
make ci
```

`make ci` is the local core gate. The single-server browser integration is:

```sh
scripts/test-local-dev.sh
```

The script expects running containers named `mysql` and `redis`. Override them
with `KIRBY_TEST_MYSQL_CONTAINER` and `KIRBY_TEST_REDIS_CONTAINER`.
It starts and removes a disposable S3-compatible container on port 29300
(override with `KIRBY_TEST_S3_PORT`).

The CI browser regression, `scripts/ci/integration.sh`, requires a disposable,
empty MySQL database plus Redis and prepared S3 storage. It starts the backend
without an administrator, runs the `/setup` browser tests to create
`admin`, then runs
the existing user journey. Do not point this script at an existing deployment;
its setup tests require an uninitialized database.

## Backend entry point and build version

The executable lives in `server/cmd/kirby` as `package main`. After `make generate`,
run it from `server/` with `go run ./cmd/kirby`. Local development uses `make dev`.

Build metadata lives in `cmd/kirby/version.go`. Release builds inject
`main.Version`, `main.Commit`, and `main.BuildDate` with `-ldflags -X`.
For example, `make -C server build VERSION=1.2.3 COMMIT=abc123 BUILD_DATE=2026-12-07T00:00:00Z`.
The command passes the release version to the Kratos application; internal
packages do not import the command package. `kirby --version` includes the
release version, source commit, and build timestamp.

## Backend dependency injection

After changing constructors or a layer's `ProviderSet`, regenerate the command's
Wire initializer and run the backend checks:

```sh
cd server
make generate-mocks generate-wire
go test ./...
make lint
```

Business services and logic live directly in `internal/service` and
`internal/logic`. Name files by business area and keep transport setup in
`internal/server`, persistence resources in `internal/infra`, and reusable
helpers in `internal/util`.

## Generated test dependencies

`go.uber.org/mock v0.6.0` supplies gomock and the pinned `mockgen` tool.
Repository interfaces use `internal/repository/mock_repository`; permissions,
transactions, cache, password hashing, and object storage have corresponding
`mock_*` packages.

```sh
make mock
```

From the repository root, this target delegates to `server/Makefile`. Its
`mock` recipe scans all packages under
`server/internal`, discovers exported interface declarations, and generates
`mock_gen.go` plus `provider_gen.go` in each `mock_<package>` directory. Generated
mock packages, test files, and build-excluded files are skipped. New public
interfaces and new packages require no extra registration. Private interfaces
and selected external contracts have explicit commands in the same recipe.
There are no package-level `mock.go` generation files.

For one package, run from `server/`:

```sh
go run ./tools/mockgen -source ./internal/repository
```

`internal/logic/suite.go` defines the single shared `TestContainer`.
`wire.go` selects mock provider sets, whose interface bindings assemble the
logic dependency graph. Tests call `wireTestContainer(t)`, select a logic instance,
and set expectations on its injected dependencies with a generated mock type
assertion. All logic instances share the same mocks and gomock controller.
Common cache, password, and transaction behavior belongs in `TestContainer`
methods; scenario fixtures only configure expectations on existing mocks.
Do not add dependency containers, override callbacks, or per-logic injectors.

Wire does not load `_test.go` files, even with the `wireinject` build tag.
Keep its inputs in `suite.go` and `wire.go` with `//go:build wireinject`.
The injector stays beside the suite declarations so Wire copies those declarations
into the generated test file.

The suite source is enabled only during Wire generation. `make generate-wire`
writes its implementation to `mock_wire_gen_test.go`, keeping testing, sqlmock,
and gomock out of the production dependency graph. Configure `EXPECT()` calls
for each scenario. Fixture structs retain test inputs and observed state;
stateful scenarios use `DoAndReturn` callbacks. Permission-denial tests must
leave forbidden writes without expectations. Do not add handwritten dependency
implementations.

Run `make -C server generate` after interface or constructor changes. It generates
Proto, model, mockgen, and Wire output in order. `generate-mocks` remains an alias
for `mock`. Commit generated mocks and Wire sources; API Go output stays ignored.
`scripts/ci/check-generated.sh` checks that consecutive generations are identical.

## Database models and backend checks

The database layer uses `github.com/yvvlee/lorm v1.1.7`. Models declare `lorm`
column tags; repositories embed `*lorm.Repository[*model.X]` and receive the
shared `infra.DB` engine. Regenerate column metadata after changing
models:

```sh
make -C server generate-models
```

Use `model.X_Cols()` to access generated column names without creating a model
instance. Query `Get(ctx)` returns `(model, error)`; no matching row returns
`nil, nil`, so callers that need an existence check compare the model with nil.

Queries must explicitly apply project/environment scope. Mutable updates
include the expected version and advance it once; deletes remove rows
physically.
Business transactions use the same lorm engine and pass the transaction context
to every repository operation. Test transaction substitutes live only in tests.
Schema initialization still uses the embedded MySQL/PostgreSQL DDL under a
connection-scoped database lock; SQL argument logging is disabled because
credentials and installation secrets are stored as parameters.

`make -C server lint-tools` builds and prints the pinned golangci-lint version
using `go tool golangci-lint`. `make -C server lint` runs golangci-lint, the
remaining local checks, and `go vet`.

- Complexity is checked by `gocognit`, `gocyclo`, `nestif`, and `funlen`; there
  is no separate two-level nesting limit in the checker.
- `revive/argument-limit` caps parameters at five. Wire constructors document
  their exceptions with a rule-specific inline directive.
- `inamedparam` requires names for interface parameters.
- `loggercheck` checks structured logging pairs, including standard slog calls.
- `revive/exported` checks exported function and method comments.
- `tools/stylecheck` retains only checks without an equivalent built-in rule:
  explicit constants (no `iota`), separate field lines, and the required
  `Parameters`, `Returns`, and `Throws` documentation sections.

Generated and test code are excluded from production style rules; both remain
included in compilation and tests.

## Protobuf generation

Files under `server/api` are the source of truth. Generated Go files are ignored by Git and created before development, checks and builds.

```sh
make -C server generate
scripts/ci/check-generated.sh
```

Do not edit generated files. HTTP and error helpers use the official Kratos
generators pinned in `server/go.mod`. HTTP JSON options are configured through
Kratos in `server/internal/server/codec.go`; no JSON methods are generated.

## Frontend

The administration application uses React 19, TypeScript 6, Ant Design 5,
TanStack Query, and Formily React. Run:

```sh
cd web
npm run lint
npm run typecheck
npm run test -- --run
npm run build
npm run test:e2e
```

Vite proxies `/api` and the S3 bucket path to `KIRBY_DEV_API_TARGET`.
The bucket defaults to `kirby`; set `KIRBY_DEV_S3_BUCKET` to match a different
configured bucket. Kirby forwards storage requests to S3.

The browser always calls the relative `/api` URL. During development, open the
Vite address and let its proxy forward requests; the proxy preserves the browser's
Host header so it matches Origin. In production, Kirby serves the built frontend
and API from the same origin. The backend does not enable CORS or grant cross-origin
preflight requests. Its same-origin validation remains enabled.

Direct browser uploads to S3 still require the storage provider's CORS policy,
as described in the deployment guide. The indirect `github.com/rs/cors` Go
dependency belongs to the Buf code-generation tool, not the Kirby HTTP server.

## Source boundary

The standalone repository must build without the former `dashboard` and `old`
source trees. Do not add private domains, private registries, private Go
proxies, old source paths, or organization-only credentials. See
`docs/source-provenance.md` for the copied-code boundary.

## Dependency changes

Commit `go.mod`, `go.sum`, `package.json`, and `package-lock.json` changes
together. Run license and security checks. Release CI attaches per-platform SBOMs to
Docker images; GitHub Release retains only automatic source archives. For local inspection, run
`scripts/generate-sbom.sh --working-tree`; its `dist/sbom/` output is ignored by
Git and must not be committed.

## Precompressed web assets

`npm --prefix web run build` uses `vite-plugin-compression` to produce gzip
sidecars for HTML, JavaScript, CSS, JSON, and SVG files larger than 1 KiB.
Original files remain available for clients that do not accept gzip. Docker
copies both versions into `/srv/`; no runtime compression is required.

The Go static handler uses `github.com/lpar/gzipped/v2` over the confined
`os.Root` filesystem to negotiate the response encoding. The root and `/index.html` serve the precompressed index. Page routes use
Hash URLs such as `/#/projects`; other server paths do not fall back to HTML. Responses vary by `Accept-Encoding`; hashed assets
retain immutable caching and the index retains `no-cache`. Vite dev mode is
unchanged.

## Browser routes

The browser uses Hash routing (`/#/projects`, `/#/login`, and
`/#/invitations/TOKEN`). Only `/` and `/index.html` serve the entry point;
`/assets/` serves static resources. Missing resources and old History URLs
return 404. API URLs are unchanged. Vite development uses the same Hash URLs.
The static filesystem is opened once; Wire closes it through its cleanup chain.

## Proto and tool dependencies

`server/buf.yaml` declares Google APIs, PGV validation options, and Kratos error
options. `server/buf.lock` locks their registry commits and checksums.
`server/buf.gen.yaml` invokes the Go-module-managed plugins through `go tool`.
Only runtime services receive gRPC stubs; management services remain HTTP-only.
The local error definitions are in `api/errors/reason.proto`, avoiding a path
collision with the upstream `errors/errors.proto` options.

From `server/`:

```sh
# Explicitly update Proto dependencies, then commit buf.lock.
make proto-deps
# Generate from the committed lock without updating dependency versions.
make generate
# Add or update a Go tool, then commit go.mod and go.sum.
go get -tool example.com/tool/cmd/tool@v1.2.3
go mod tidy
```

Use `make tools` to precompile the declared tools into Go's build cache. Normal
`go tool` invocations build on demand. Initial downloads require access to the
Go module proxy and buf.build. Buf does not generate dependencies into api/.

## Kratos v3 and logging

Kratos core is pinned to v3.0.0. HTTP/error generators use
v3.0.0-20261123032133-56cfd65deee9. The core `encoding/protojson` codec is also
registered under `json`, so HTTP clients use `application/json` with protobuf
JSON semantics for both requests and responses. This preserves proto field names,
default values and string-encoded 64-bit integers; ordinary Go structs and maps
are not accepted by this codec. Buf maps upstream errors/errors.proto to the v3
Go errors package.

Application, framework and lorm logs share a standard slog JSON handler. The
handler preserves _LEVEL_, _TS_, _MSG_, _CALLER_, _APP_ and _VER_; lorm receives
the same logger directly and SQL arguments remain disabled. Zap is no longer
an application dependency; Buf still uses it in its tool dependency graph.

Recovery, selector and PGV validation use official Kratos middleware. HTTP and
gRPC request logging remain metadata-only because official logging serializes
request arguments. Redis fixed-window limiting remains custom to retain shared
per-identity counters. JWT verification stays in the shared session token manager
to keep key rotation, issuer/audience checks and session revocation consistent
across HTTP and non-transport consumers; adding transport JWT parsing would
repeat verification. API Key, project permissions and origin checks remain
application policy.

## Proto source conventions

Only `.proto` sources are tracked under `server/api`; Go output is generated
locally and in CI. Use `make -C server dev`, `test`, `test-race`, `lint`, or
`build` to generate before compilation. Run `make -C server generate` before
invoking raw `go` commands in a fresh checkout. Docker builds also generate
inside the build stage, without relying on files from the host.

Every message, field, enum, enum value and RPC has an English comment. Message
fields use lower camel case with Go-style initialisms: `id`, `projectID`,
`uploadURL`, and `createdAt`. HTTP JSON and query names use those exact field
names. Message field numbers are contiguous, starting at one; obsolete reserved
declarations are removed. Enum numbers retain their application meaning.
