GO ?= go
BINARY ?= bin/kirby
VERSION ?= dev
COMMIT ?= unknown
BUILD_DATE ?= unknown
LDFLAGS := -s -w \
	-X main.Version=$(VERSION) \
	-X main.Commit=$(COMMIT) \
	-X main.BuildDate=$(BUILD_DATE)

.PHONY: tools proto-deps generate check-generate generate-models generate-mocks mock generate-wire fmt lint lint-tools test test-race build dev clean

tools:
	$(GO) build tool

generate:
	$(GO) tool buf build
	@find api proto -type f -name '*.go' -delete
	@find internal/conf -type f -name '*.pb*.go' -delete
	$(GO) tool buf generate
	$(GO) fmt ./api/... ./proto/... ./internal/conf/...
	$(MAKE) generate-models generate-mocks generate-wire

proto-deps:
	$(GO) tool buf dep update

generate-models:
	cd internal/model && $(GO) tool lormgen .

generate-mocks: mock

mock:
	$(GO) tool mockgen -source=internal/infra/s3.go -exclude_interfaces=ObjectStorage -destination=internal/infra/s3_mock_gen_test.go -package=infra
	$(GO) run ./tools/mockgen -all -source ./internal/...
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

check-generate: generate
	@git diff --exit-code

lint:
	@test -z "$$(gofmt -l .)"
	$(GO) tool golangci-lint run --config .golangci.yml ./...
	$(GO) run ./tools/stylecheck
	$(GO) vet ./...

test:
	$(GO) test ./...

build:
	$(GO) build -trimpath -ldflags "$(LDFLAGS)" -o $(BINARY) ./cmd/kirby

test-race:
	$(GO) test -race ./...

dev:
	KIRBY_CONFIG_PATH=../.local/config.yaml $(GO) run ./cmd/kirby serve

clean:
	$(GO) clean -testcache
