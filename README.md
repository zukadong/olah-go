# olah-go

> ⚠️ **Disclaimer**: This project is in an early and immature stage. It is primarily developed by AI and has NOT been validated in any production environment. Use at your own risk.

A high-performance HuggingFace mirror proxy service written in Go, with local caching, range request support, and Prometheus monitoring.

## Architecture

```
┌─────────────────────────────────────────────────────────────────────┐
│                           olah-go                                    │
├─────────────────────────────────────────────────────────────────────┤
│                                                                      │
│  ┌──────────┐    ┌──────────┐    ┌──────────────┐                   │
│  │  Fiber   │───▶│  Router  │───▶│   Handlers   │                   │
│  │  (HTTP)  │    │          │    │              │                   │
│  └──────────┘    └──────────┘    └──────┬───────┘                   │
│                                          │                           │
│                                          ▼                           │
│                                  ┌──────────────┐                   │
│                                  │   Services   │                   │
│                                  │              │                   │
│                                  │ • MetaService│                   │
│                                  │ • FileService│                   │
│                                  └──────┬───────┘                   │
│                                          │                           │
│                          ┌───────────────┼───────────────┐          │
│                          ▼               ▼               ▼          │
│                  ┌──────────────┐ ┌────────────┐ ┌────────────┐    │
│                  │   Upstream   │ │   Cache    │ │   Redis    │    │
│                  │   Client     │ │ (FileSystem)│ │ (Optional) │    │
│                  └──────┬───────┘ └─────┬──────┘ └────────────┘    │
│                          │               │                           │
└──────────────────────────┼───────────────┼───────────────────────────┘
                           │               │
                           ▼               ▼
                  ┌──────────────┐  ┌────────────┐
                  │ HuggingFace  │  │   Local    │
                  │   Upstream   │  │   Disk     │
                  └──────────────┘  └────────────┘
```

## Features

- **Multi-Platform Proxy**: Support for HuggingFace, Ollama, and ModelScope
- **Local File Caching**: Filesystem-based cache with LRU/FIFO/LARGE_FIRST cleanup strategies
- **Range Request Support**: Partial content downloads with proper HTTP range handling
- **Streaming Downloads**: Efficient streaming proxy without buffering entire files in memory
- **Prometheus Metrics**: Built-in `/metrics` endpoint for monitoring
- **Graceful Shutdown**: Clean server shutdown with in-flight request handling
- **Wire DI**: Compile-time dependency injection for clean architecture
- **Docker Ready**: Multi-stage Dockerfile and docker-compose for easy deployment

## Quick Start

### Prerequisites

- Go 1.23+
- (Optional) Redis for metadata caching
- (Optional) Docker & Docker Compose

### Run Locally

```bash
# Clone the repository
git clone https://github.com/zukadong/olah-go.git
cd olah-go

# Run directly
make run

# Or build and run
make build
./bin/olah-go -config ./config/config.yaml
```

### Docker Deployment

```bash
# Build and run with Docker Compose
make docker-up

# With Redis and Prometheus monitoring
docker compose -f docker/docker-compose.yaml --profile with-redis --profile monitoring up -d

# Stop
make docker-down
```

### Usage with huggingface-cli

```bash
# Set the mirror endpoint
export HF_ENDPOINT=http://localhost:8080

# Download a model
huggingface-cli download meta-llama/Llama-2-7b-hf
```

## Project Structure

```
olah-go/
├── cmd/                    # Application entry point & Wire injection
│   ├── main.go
│   ├── wire.go
│   └── wire_gen.go
├── config/                 # Configuration files
│   └── config.yaml
├── docker/                 # Docker deployment files
│   ├── Dockerfile
│   ├── docker-compose.yaml
│   └── prometheus.yml
├── internal/               # Private application code
│   ├── cache/              # Cache interface & filesystem implementation
│   ├── handler/            # HTTP request handlers
│   ├── model/              # Domain models & constants
│   ├── router/             # Route registration
│   ├── server/             # HTTP server lifecycle
│   ├── service/            # Business logic layer
│   └── upstream/           # Upstream HuggingFace client
├── pkg/                    # Public reusable packages
│   ├── app/                # Application lifecycle management
│   ├── config/             # Configuration loading & validation
│   └── logger/             # Structured logging setup
├── Makefile
├── go.mod
└── README.md
```

## Configuration

See `config/config.yaml` for all available options:

| Section    | Key             | Description                          | Default          |
|------------|-----------------|--------------------------------------|------------------|
| server     | port            | HTTP listen port                     | 8080             |
| server     | online          | Fetch from upstream on cache miss    | true             |
| upstream   | host            | Upstream HuggingFace host            | huggingface.co   |
| download   | blockSize       | Download block size (bytes)          | 8388608 (8MB)    |
| download   | maxConcurrency  | Max goroutines per file download     | 8                |
| cache      | rootPath        | Local cache directory                | ./repos          |
| cache      | sizeLimit       | Max cache size (bytes)               | 100GB            |
| cache      | cleanStrategy   | Cache eviction strategy              | LRU              |
| redis      | enabled         | Enable Redis for metadata            | false            |

## API Endpoints

| Method | Path | Description |
|--------|------|-------------|
| GET | `/info` | Service information |
| GET | `/api/v1/health` | Health check |
| GET | `/api/v1/version` | Version info |
| GET | `/metrics` | Prometheus metrics |
| GET/HEAD | `/api/:repoType/:org/:repo/revision/:revision` | Repository metadata |
| GET | `/api/whoami-v2` | User identity |
| GET/HEAD | `/:repoType/:org/:repo/resolve/:commit/*filePath` | File download |
| GET/HEAD | `/:orgOrRepoType/:repo/resolve/:commit/*filePath` | File download (alt) |

## Development

```bash
# Run tests
make test

# Run tests with coverage
make test-cover

# Regenerate Wire code
make wire

# Lint
make lint
```

## Tech Stack

- **Go 1.23** - Language
- **GoFiber v3** - HTTP framework
- **Wire** - Compile-time dependency injection
- **Zap** - Structured logging
- **Prometheus** - Metrics & monitoring
- **Redis** - Optional metadata cache
- **Docker** - Containerization

## Acknowledgements

This project is inspired by [olah](https://github.com/vtuber-plan/olah), a HuggingFace mirror proxy implemented in Python.

## License

Apache 2.0
