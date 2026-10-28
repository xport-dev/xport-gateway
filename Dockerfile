# Xport Gateway — production image (distroless, non-root).
# GoReleaser copies the compiled static binary (CGO_ENABLED=0) into the
# build context as xport-gateway. Configuration comes from environment
# variables (XPORT_GATEWAY_*) or a YAML file mounted at
# /etc/xport/gateway.yaml.
FROM gcr.io/distroless/static-debian12:nonroot
COPY xport-gateway /usr/local/bin/xport-gateway
ENTRYPOINT ["/usr/local/bin/xport-gateway"]
