# syntax=docker/dockerfile:1

FROM golang:1.26-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
# modernc.org/sqlite is pure Go, so the binary builds without cgo.
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/paradox ./cmd/paradox

FROM alpine:3.22
# git is needed at runtime for Git projects (ls-remote and clone).
RUN apk add --no-cache git ca-certificates \
    && addgroup -S paradox && adduser -S -G paradox paradox \
    && mkdir -p /app/data && chown paradox:paradox /app/data
WORKDIR /app
COPY --from=build /out/paradox /usr/local/bin/paradox
ENV PARADOX_ADDR=0.0.0.0:8080 \
    PARADOX_DB_PATH=/app/data/paradox.db \
    PARADOX_REPOS_DIR=/app/data/repos \
    PARADOX_SECRET_KEY_FILE=/app/data/secret.key
USER paradox
VOLUME ["/app/data"]
EXPOSE 8080
ENTRYPOINT ["paradox"]
