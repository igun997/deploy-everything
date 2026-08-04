# syntax=docker/dockerfile:1.7
#
# Multi-stage, multi-arch build for deploy-everything.
#
# Targets:
#   server  (default) -> gRPC PaaS server, listens on $GRPC_PORT (50051)
#   cli               -> deploy-everything CLI (entrypoint = binary)
#
# Build examples:
#   docker build -t deploy-everything:dev .
#   docker build --target cli -t deploy-everything-cli:dev .
#   docker build --build-arg VERSION=v1.2.3 --build-arg COMMIT=$(git rev-parse --short HEAD) .

ARG GO_VERSION=1.25

# ---------- deps ----------
FROM --platform=$BUILDPLATFORM golang:${GO_VERSION}-alpine AS deps
WORKDIR /src
RUN apk add --no-cache git ca-certificates
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod \
    go mod download

# ---------- build ----------
FROM deps AS build
ARG TARGETOS
ARG TARGETARCH
ARG VERSION=dev
ARG COMMIT=none
ARG BUILD_DATE=unknown

COPY . .

# CGO off => static binaries that run on distroless/scratch.
ENV CGO_ENABLED=0
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    GOOS=${TARGETOS} GOARCH=${TARGETARCH} \
    go build -trimpath \
      -ldflags "-s -w \
        -X github.com/igun997/deploy-everything/internal/version.Version=${VERSION} \
        -X github.com/igun997/deploy-everything/internal/version.Commit=${COMMIT} \
        -X github.com/igun997/deploy-everything/internal/version.Date=${BUILD_DATE}" \
      -o /out/grpc-server ./cmd/grpc-server

RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    GOOS=${TARGETOS} GOARCH=${TARGETARCH} \
    go build -trimpath \
      -ldflags "-s -w \
        -X github.com/igun997/deploy-everything/internal/version.Version=${VERSION} \
        -X github.com/igun997/deploy-everything/internal/version.Commit=${COMMIT} \
        -X github.com/igun997/deploy-everything/internal/version.Date=${BUILD_DATE}" \
      -o /out/deploy-everything .

# ---------- server (default) ----------
FROM gcr.io/distroless/static-debian12:nonroot AS server
ARG VERSION=dev
ARG COMMIT=none
ARG BUILD_DATE=unknown
LABEL org.opencontainers.image.title="deploy-everything gRPC server" \
      org.opencontainers.image.description="gRPC PaaS adapter for Easypanel" \
      org.opencontainers.image.source="https://github.com/igun997/deploy-everything" \
      org.opencontainers.image.licenses="MIT" \
      org.opencontainers.image.version="${VERSION}" \
      org.opencontainers.image.revision="${COMMIT}" \
      org.opencontainers.image.created="${BUILD_DATE}"

COPY --from=build /out/grpc-server /usr/local/bin/grpc-server
COPY --from=build /out/deploy-everything /usr/local/bin/deploy-everything

ENV GRPC_PORT=50051
EXPOSE 50051
USER nonroot:nonroot
ENTRYPOINT ["/usr/local/bin/grpc-server"]

# ---------- cli ----------
FROM gcr.io/distroless/static-debian12:nonroot AS cli
ARG VERSION=dev
ARG COMMIT=none
ARG BUILD_DATE=unknown
LABEL org.opencontainers.image.title="deploy-everything CLI" \
      org.opencontainers.image.description="CLI for Easypanel tRPC control" \
      org.opencontainers.image.source="https://github.com/igun997/deploy-everything" \
      org.opencontainers.image.licenses="MIT" \
      org.opencontainers.image.version="${VERSION}" \
      org.opencontainers.image.revision="${COMMIT}" \
      org.opencontainers.image.created="${BUILD_DATE}"

COPY --from=build /out/deploy-everything /usr/local/bin/deploy-everything
USER nonroot:nonroot
ENTRYPOINT ["/usr/local/bin/deploy-everything"]
