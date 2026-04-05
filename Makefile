BINARY   := haebee
CMD_PATH := ./cmd/haebee
BIN_DIR  := ./bin

.PHONY: build test test-integration lint dev down clean

## build: Compile a statically-linked binary to ./bin/haebee
build:
	@mkdir -p $(BIN_DIR)
	CGO_ENABLED=0 go build -o $(BIN_DIR)/$(BINARY) $(CMD_PATH)

## test: Run all unit tests with race detector
test:
	go test -race ./...

## test-integration: Run integration tests (requires Docker)
test-integration:
	go test -race -tags=integration ./...

## lint: Run go vet and check formatting
lint:
	go vet ./...
	@if [ -n "$$(gofmt -l .)" ]; then \
		echo "The following files need formatting:"; \
		gofmt -l .; \
		exit 1; \
	fi

## dev: Build Docker image and start butler + cloudflared via Docker Compose
dev:
	docker compose up --build

## down: Stop and remove Docker Compose services
down:
	docker compose down

## clean: Remove build artefacts
clean:
	rm -rf $(BIN_DIR)
