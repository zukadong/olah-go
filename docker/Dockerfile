FROM golang:1.23-alpine AS builder

LABEL stage=gobuilder

ENV CGO_ENABLED=0
ENV GOPROXY=https://goproxy.cn,direct

RUN apk add --no-cache git

WORKDIR /app

COPY go.mod go.sum ./
RUN go mod download

COPY . .

RUN go install github.com/google/wire/cmd/wire@latest && \
    cd cmd/ && wire gen ./...

RUN mkdir -p bin/ && \
    CGO_ENABLED=0 GOOS=linux GOARCH=amd64 \
    go build -ldflags "-s -w -X main.Version=$(cat VERSION 2>/dev/null || echo 0.1.0)" \
    -o ./bin/olah-go ./cmd/

# --- Runtime stage ---
FROM alpine:3.19

RUN apk add --no-cache ca-certificates tzdata

WORKDIR /app

COPY --from=builder /app/bin/olah-go .
COPY --from=builder /app/config/config.yaml ./config/config.yaml

RUN mkdir -p repos log

EXPOSE 8080

VOLUME ["/app/repos", "/app/log"]

ENTRYPOINT ["./olah-go"]
CMD ["-config", "./config/config.yaml"]
