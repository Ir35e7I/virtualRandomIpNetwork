# ============================================================
# Stage 1: Build
# ============================================================
FROM golang:1.26-alpine AS builder

RUN apk add --no-cache git ca-certificates tzdata

WORKDIR /src

# Cache dependencies first (leveraging Docker layer caching)
COPY go.mod go.sum ./
RUN go mod download

# Build the binary
COPY . .
ARG VERSION=dev
ARG COMMIT=unknown
ARG BUILD_TIME=unknown

RUN --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 go build \
    -ldflags="-s -w -X main.Version=${VERSION} -X main.Commit=${COMMIT} -X main.BuildTime=${BUILD_TIME}" \
    -o /usr/local/bin/vrin \
    ./cmd/vrin/

# ============================================================
# Stage 2: Runtime
# ============================================================
FROM alpine:3.24

RUN apk add --no-cache \
    ca-certificates \
    tzdata \
    iptables \
    iproute2 \
    bash \
    curl

# Copy the binary
COPY --from=builder /usr/local/bin/vrin /usr/local/bin/vrin

# Copy scripts
COPY scripts/proton-rotate.sh /usr/local/bin/proton-rotate.sh
COPY scripts/install.sh /usr/local/bin/install-vrin.sh
RUN chmod +x /usr/local/bin/proton-rotate.sh /usr/local/bin/install-vrin.sh

# Create config directory
VOLUME ["/root/.vrin"]

# Health check
HEALTHCHECK --interval=60s --timeout=10s --start-period=5s --retries=3 \
    CMD vrin status || exit 1

ENTRYPOINT ["vrin"]
CMD ["--help"]
