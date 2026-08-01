# syntax=docker/dockerfile:1.7

FROM golang:1.26-alpine AS build

WORKDIR /src

COPY go.mod ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build \
    -trimpath \
    -buildvcs=false \
    -ldflags="-s -w -buildid=" \
    -o /out/gemini-web-runtime \
    ./cmd/runtime

FROM alpine:3.22

RUN apk add --no-cache ca-certificates wget \
    && addgroup -S -g 10001 gwr \
    && adduser -S -D -H -u 10001 -G gwr gwr \
    && mkdir -p /app /etc/gwr /tmp \
    && chown -R gwr:gwr /app /tmp \
    && chmod 1770 /tmp

COPY --from=build --chown=10001:10001 /out/gemini-web-runtime /app/gemini-web-runtime

WORKDIR /app
USER 10001:10001

ENV GOTRACEBACK=none

EXPOSE 4982

HEALTHCHECK --interval=30s --timeout=5s --start-period=15s --retries=3 \
    CMD wget --quiet --tries=1 --spider http://127.0.0.1:4982/internal/v1/health/live || exit 1

ENTRYPOINT ["/app/gemini-web-runtime"]
