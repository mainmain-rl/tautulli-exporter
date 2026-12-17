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

# Final stage: distroless static (no shell, no package manager), which ships
# the CA certificates (HTTPS to Tautulli), /etc/passwd and tzdata. Pinned by
# digest; Dependabot proposes updates.
FROM gcr.io/distroless/static-debian13:nonroot@sha256:8ce6dd87e9823c5b48dcfb2c8604714ccb351ce59607327bcc4957448da279b5

WORKDIR /app

# Copy the binary from the builder stage
COPY --from=builder /app/tautulli-exporter .

# Run as the numeric non-root "nonroot" user (Kubernetes runAsNonRoot can
# verify a numeric UID)
USER 65532:65532

# Expose the metrics port
EXPOSE 9105

# Health check: the binary probes its own /health (liveness); no curl/wget here
HEALTHCHECK --interval=30s --timeout=5s --start-period=5s --retries=3 \
    CMD ["/app/tautulli-exporter", "healthcheck"]

# Default environment variables
ENV LISTEN_PORT=9105 \
    LOG_LEVEL=info

# Command to run the application
ENTRYPOINT ["/app/tautulli-exporter"]
