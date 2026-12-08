GO ?= go
BINARY ?= bin/kirby
VERSION ?= dev
COMMIT ?= unknown
BUILD_DATE ?= unknown
LDFLAGS := -s -w \
	-X main.Version=$(VERSION) \
	-X main.Commit=$(COMMIT) \
	-X main.BuildDate=$(BUILD_DATE)

.PHONY: tools proto-deps generate generate-models generate-mocks mock generate-wire fmt lint lint-tools test test-race build dev clean

tools:
	$(GO) build tool

generate:
	$(GO) tool buf build
	@find api -type f -name '*.go' -delete
	$(GO) tool buf generate
	$(GO) fmt ./api/...
	$(MAKE) generate-models generate-mocks generate-wire

proto-deps:
	$(GO) tool buf dep update

generate-models:
	cd internal/model && $(GO) tool lormgen .

generate-mocks: mock

mock:
	$(GO) run ./tools/mockgen -all -source ./internal/...
	$(GO) tool mockgen -source=internal/permission/permission.go -destination=internal/permission/mock_source_gen_test.go -package=permission -mock_names=source=MockSource
	$(GO) tool mockgen -destination=internal/testutil/mock_transport/mock_gen.go -package=mock_transport github.com/go-kratos/kratos/v3/transport Transporter,Header
	$(GO) tool mockgen -destination=internal/testutil/mock_io/mock_gen.go -package=mock_io io Reader,Writer

generate-wire:
	$(GO) tool wire ./cmd/kirby
	$(GO) tool wire gen -output_file_prefix mock_ ./internal/logic
	mv internal/logic/mock_wire_gen.go internal/logic/mock_wire_gen_test.go

fmt:
	$(GO) fmt ./...

lint-tools:
	$(GO) tool golangci-lint version

lint: generate
	@test -z "$$(gofmt -l .)"
	$(GO) tool golangci-lint run --config .golangci.yml ./...
	$(GO) run ./tools/stylecheck
	$(GO) vet ./...

test: generate
	$(GO) test ./...

build: generate
	$(GO) build -trimpath -ldflags "$(LDFLAGS)" -o $(BINARY) ./cmd/kirby

test-race: generate
	$(GO) test -race ./...

dev: generate
	KIRBY_CONFIG_PATH=../.local/config.yaml $(GO) run ./cmd/kirby serve

clean:
	$(GO) clean -testcache
