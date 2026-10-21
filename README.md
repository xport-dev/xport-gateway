# Xport Gateway

Terminates traffic for `*.xport.sh` and routes it to [Xport
relays](https://github.com/xport-dev/xport-relay). The gateway is the
public edge of the Xport infrastructure: it holds the wildcard TLS
certificate and decides, by the first DNS label of the Host header
(the session name), which relay receives the request. The original Host
header is preserved so relays can resolve the session.

## Status

Early development. Implemented so far:

- Reverse proxy routing by session name (Host header)
- Per-name upstream table with default fallback
- Optional TLS termination (wildcard certificate)
- Health endpoint, graceful shutdown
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

## Configuration

Configuration file: `/etc/xport/gateway.yaml` (override the directory
with `XPORT_GATEWAY_CONFIG_DIR`). Every option also works as an
environment variable, e.g. `XPORT_GATEWAY_SERVER_PORT` or
`XPORT_GATEWAY_ROUTING_DEFAULT_UPSTREAM`.

## Test

```bash
go test ./...
```

## License

Business Source License 1.1 — source available.
Copyright (c) 2026 HostAtlas Technologies LLC, an Akyros Labs subsidiary.
Each version converts to the GNU GPL v3.0 or later four years after publication.
