# Build stage
FROM golang:1.26-alpine AS builder

WORKDIR /app

# Copy go.mod and go.sum
COPY go.mod go.sum ./

# Download dependencies
RUN go mod download
RUN go mod verify

# Copy source code
COPY internal/. internal/.
COPY cmd/. cmd/.

# Build the application (version and commit injected at build time;
# the version defaults to "dev")
ARG VERSION=dev
ARG REVISION=
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath \
    -ldflags "-s -w -X main.Version=${VERSION} -X tautulli-exporter/internal/metrics.Revision=${REVISION}" \
    -o tautulli-exporter ./cmd/tautulli-exporter

# Final stage (pinned minor version; Dependabot proposes updates)
FROM alpine:3.25

# Pick up security fixes published since the base image was built
RUN apk upgrade --no-cache

WORKDIR /app

# Copy the binary from the builder stage
COPY --from=builder /app/tautulli-exporter .

# Run as a non-root user
USER nobody

# Expose the metrics port
EXPOSE 9105

# Health check
HEALTHCHECK --interval=30s --timeout=5s --start-period=5s --retries=3 \
    CMD wget -qO- http://127.0.0.1:9105/health

# Default environment variables
ENV LISTEN_PORT=9105 \
    LOG_LEVEL=info

# Command to run the application
CMD ["./tautulli-exporter"]
