FROM ghcr.io/nordsecurity/nordvpn-linux/golang:ubuntu22.04-20260912@sha256:c23b80c06b1960bc977a94b8f01941b5ca97c9c724ebd160606d5675f1845664

LABEL org.opencontainers.image.source=https://github.com/NordSecurity/nordvpn-linux

RUN go install github.com/google/go-licenses@v1.6.0 && \
    go clean -cache -modcache
