FROM ghcr.io/nordsecurity/nordvpn-linux/golang:ubuntu22.04-20260912@sha256:c23b80c06b1960bc977a94b8f01941b5ca97c9c724ebd160606d5675f1845664

ARG CODEQL_VERSION=v2.27.6
ARG CODEQL_SHA256=6c79af6d18c48f23a05fc11810f35061a70134b9e143dd40d8e563703af1525a
# Bump together with CODEQL_VERSION. The matching version is in go/ql/src/qlpack.yml on the codeql-cli/<version> tag of github/codeql
ARG CODEQL_GO_QUERIES_VERSION=1.6.16
ARG PB_VERSION=3.20.1
ARG PB_SHA256=3a0e900f9556fbcac4c3a913a00d07680f0fdf6b990a341462d822247b265562

RUN apt-get update && apt-get install -y --no-install-recommends \
    build-essential \
    git \
    pkg-config \
    libxml2-dev \
    curl \
    unzip \
    python3 \
    python3-yaml \
    libsqlite3-dev \
    python3-termcolor \
    ca-certificates \
    && rm -rf /var/lib/apt/lists/*

# Install CodeQL CLI
RUN curl -fL -o codeql-linux64.zip https://github.com/github/codeql-cli-binaries/releases/download/${CODEQL_VERSION}/codeql-linux64.zip \
    && echo "${CODEQL_SHA256} codeql-linux64.zip" | sha256sum -c - \
    && unzip codeql-linux64.zip \
    && mv codeql /usr/local/codeql-home \
    && ln -s /usr/local/codeql-home/codeql /usr/local/bin/codeql \
    && rm codeql-linux64.zip

# CodeQL silently finds nothing in code newer than the Go its extractor was built with
RUN extractor_go=$(go version /usr/local/codeql-home/go/tools/linux64/go-extractor | awk '{print $2}') && \
    image_go=$(go env GOVERSION) && \
    dpkg --compare-versions "${extractor_go#go}" ge "${image_go#go}" || \
    { echo "CodeQL ${CODEQL_VERSION} extractor uses ${extractor_go} older than ${image_go}. Bump CODEQL_VERSION." >&2; exit 1; }

# Install protoc
RUN curl -fL -o protoc.zip "https://github.com/protocolbuffers/protobuf/releases/download/v${PB_VERSION}/protoc-${PB_VERSION}-linux-x86_64.zip" && \
    echo "${PB_SHA256} protoc.zip" | sha256sum -c - && \
    unzip -o protoc.zip -d /usr/local && \
    rm protoc.zip

# Download standard query packs and place them in a system-wide location
ENV CODEQL_SEARCH_PATH=/usr/local/share/codeql-packs
RUN mkdir -p /tmp/codeql-packs && \
    codeql pack download --dir /tmp/codeql-packs "codeql/go-queries@${CODEQL_GO_QUERIES_VERSION}" && \
    mkdir -p $CODEQL_SEARCH_PATH && \
    mv /tmp/codeql-packs/codeql/go-queries/* $CODEQL_SEARCH_PATH/ && \
    rm -rf /tmp/codeql-packs
