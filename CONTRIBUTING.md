# Contributing

Thanks for your interest in the Xport gateway.

## Getting Started

```bash
go build ./...
go vet ./...
go test -race ./...
```

Configuration lives in `/etc/xport/gateway.yaml` (override with
`XPORT_GATEWAY_CONFIG_DIR`); see `config.example.yaml`.

## Pull Requests

- Keep changes focused; one concern per PR.
- All Go files must be `gofmt`-clean, pass `go vet`, and include tests
  for new behavior.
- Keep files under 300 lines; split rather than grow.
- Write commit messages in English, in the imperative
  ("Add timeout to server", not "Added timeout").

## Issues

Bug reports and feature requests are welcome via the issue templates.
Security issues: see [SECURITY.md](SECURITY.md) — please report those
privately.

## License

By contributing, you agree that your contributions are licensed under
the same terms as the project (Business Source License 1.1).
