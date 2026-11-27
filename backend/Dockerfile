# ---- build -----------------------------------------------------------------
FROM golang:1.23-alpine AS build

WORKDIR /src

# Dependencies first so edits to application code reuse the cached layer.
# go.sum is committed, so this is a reproducible, checksum-verified install.
COPY go.mod go.sum ./
RUN go mod download && go mod verify

COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build \
      -trimpath -ldflags="-s -w" \
      -o /out/server ./cmd/server

# ---- run -------------------------------------------------------------------
FROM alpine:3.20

# wget is used by the compose healthcheck; ca-certificates for TLS to a
# managed Postgres.
RUN apk add --no-cache ca-certificates wget && \
    adduser -D -u 10001 app

COPY --from=build /out/server /usr/local/bin/server

USER app
EXPOSE 8080

ENTRYPOINT ["/usr/local/bin/server"]
