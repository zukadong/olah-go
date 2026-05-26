.PHONY: build run test lint wire clean docker

VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo "0.1.0")
BINARY_NAME = olah-go
BUILD_DIR = bin

# Build the binary
build:
	@echo "Building $(BINARY_NAME) $(VERSION)..."
	@mkdir -p $(BUILD_DIR)
	CGO_ENABLED=0 go build -ldflags "-s -w -X main.Version=$(VERSION)" -o $(BUILD_DIR)/$(BINARY_NAME) ./cmd/

# Run the application
run:
	go run ./cmd/ -config ./config/config.yaml

# Run tests
test:
	go test ./... -v -count=1

# Run tests with coverage
test-cover:
	go test ./... -v -count=1 -coverprofile=coverage.out
	go tool cover -html=coverage.out -o coverage.html

# Run linter
lint:
	golangci-lint run ./...

# Generate Wire injection code
wire:
	cd cmd && wire gen ./...

# Clean build artifacts
clean:
	rm -rf $(BUILD_DIR) coverage.out coverage.html

# Build Docker image
docker:
	docker build -t $(BINARY_NAME):$(VERSION) -f docker/Dockerfile .

# Run with Docker Compose
docker-up:
	docker compose -f docker/docker-compose.yaml up -d

# Stop Docker Compose
docker-down:
	docker compose -f docker/docker-compose.yaml down

# Tidy dependencies
tidy:
	go mod tidy
