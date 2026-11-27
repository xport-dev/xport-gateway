<picture>
  <source media="(prefers-color-scheme: dark)" srcset="https://cdn.xport.dev/logo/xport_logo_w.png">
  <img alt="xPort logo" src="https://cdn.xport.dev/logo/xport_logo.png" height="60">
</picture>

# xPort Gateway

*Developed and maintained by HostAtlas Technologies LLC, an Akyros Labs subsidiary.*

Terminates traffic for `*.xport.sh` and routes it to [xPort
relays](https://github.com/xport-dev/xport-relay). The gateway is the
public edge of the xPort infrastructure: it holds the wildcard TLS
certificate and decides, by the first DNS label of the Host header
(the session name), which relay receives the request. The original Host
header is preserved so relays can resolve the session.

Part of the xPort project, alongside
[xport-relay](https://github.com/xport-dev/xport-relay) and
[xport-protocol](https://github.com/xport-dev/xport-protocol). The
proprietary xPort CLI connects through it.

## Status

Early development. Implemented so far:

- Reverse proxy routing by session name (Host header)
- Host enforcement: requests outside the configured public domain are
  rejected with 421 Misdirected Request
- Per-name upstream table with default fallback
- Optional TLS termination (wildcard certificate)
- Health endpoint, graceful shutdown, server timeouts
- YAML configuration with environment overrides

## Build

```bash
go build -o gateway ./cmd/gateway
```

## Run

```bash
cp config.example.yaml /etc/xport/gateway.yaml   # or use env vars
./gateway
```

## Install

Build from source (Go 1.27+):

```bash
go build -o gateway ./cmd/gateway
```

Or use the pinned release image from GHCR (below) — there is
intentionally no `curl | sh` installer for server components.

## Docker

Multi-arch images (`linux/amd64`, `linux/arm64`) are published to GHCR on
every release:

```bash
docker run -d --name xport-gateway \
  -p 8081:8081 \
  -v "$PWD/gateway.yaml:/etc/xport/gateway.yaml:ro" \
  ghcr.io/xport-dev/xport-gateway:latest
```

Images:
`ghcr.io/xport-dev/xport-gateway:latest`,
`ghcr.io/xport-dev/xport-gateway:<tag>`.

Configuration comes from the mounted `/etc/xport/gateway.yaml` **or**
entirely from environment variables — no file needed. The most important
ones:

- `XPORT_GATEWAY_SERVER_PORT` — listen port (inside the container)
- `XPORT_GATEWAY_SERVER_PUBLIC_DOMAIN` — wildcard domain terminating here
- `XPORT_GATEWAY_ROUTING_DEFAULT_UPSTREAM` — relay receiving all traffic
- `XPORT_GATEWAY_TLS_CERT_FILE` / `XPORT_GATEWAY_TLS_KEY_FILE` — TLS

A [docker-compose.yml](docker-compose.yml) example is included for
convenience (also shows the relay alongside).

## Release (maintainers)

Push a tag to publish:

```bash
git tag v0.1.0 && git push origin v0.1.0
```

`.github/workflows/release.yml` builds with GoReleaser, publishes a
GitHub release plus a multi-arch GHCR image, and uploads the binaries
and `version.json` to the `xport-sh-installer` R2 bucket — the
operator's own update channel for the hosted fleet (self-hosters use
the GH release or the image). Required GitHub secrets: `R2_ACCOUNT_ID`,
`R2_ACCESS_KEY`, `R2_SECRET_ACCESS_KEY`; variable: `R2_BASE_URL`
(public bucket URL). The GHCR image push uses `GITHUB_TOKEN`
automatically — no extra secret. A published version is immutable —
re-publishing the same tag fails on purpose.

## Configuration

Configuration file: `/etc/xport/gateway.yaml` (override the directory
with `XPORT_GATEWAY_CONFIG_DIR`). Every option also works as an
environment variable, e.g. `XPORT_GATEWAY_SERVER_PORT` or
`XPORT_GATEWAY_ROUTING_DEFAULT_UPSTREAM`.

`server.public_domain` is **enforced**: requests whose Host is not the
configured apex or a single-level subdomain of it (e.g. `xport.sh` or
`k7fz2.xport.sh`, case-insensitive) are rejected with 421 Misdirected
Request. Requests matching the domain get the original Host header
passed upstream intact, so relays can resolve the session.

## Test

```bash
go test ./...
```

## License

Business Source License 1.1 — source available.
Copyright (c) 2026 HostAtlas Technologies LLC, an Akyros Labs subsidiary.
Self-hosting for yourself and your organization is permitted; offering a
competing hosted service to third parties is not. Each version converts
to the Apache License 2.0 four years after publication.
