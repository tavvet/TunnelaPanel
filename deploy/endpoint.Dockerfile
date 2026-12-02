# syntax=docker/dockerfile:1
FROM debian:bookworm-slim AS release
ARG TARGETARCH
RUN apt-get update \
    && apt-get install -y --no-install-recommends ca-certificates curl tar \
    && rm -rf /var/lib/apt/lists/*
# Release hashes are supplied by the official GitHub release metadata:
# https://github.com/TrustTunnel/TrustTunnel/releases/expanded_assets/v1.3.1
RUN set -eu; \
    case "$TARGETARCH" in \
      amd64) arch=x86_64; digest=29fd330eafab37eb8ab668dcbd57aa8f99b46e26b268e5dc9b416a483fadca97 ;; \
      arm64) arch=aarch64; digest=b82795893d50ea1ffe92fe5712d14282a024e87ee968cca25afdc4cb0aae6238 ;; \
      *) echo "Unsupported TARGETARCH: $TARGETARCH" >&2; exit 1 ;; \
    esac; \
    curl --fail --show-error --location --retry 3 \
      "https://github.com/TrustTunnel/TrustTunnel/releases/download/v1.3.1/trusttunnel-v1.3.1-linux-${arch}.tar.gz" \
      -o /tmp/trusttunnel.tar.gz; \
    echo "$digest  /tmp/trusttunnel.tar.gz" | sha256sum -c -; \
    mkdir -p /release; \
    tar -xzf /tmp/trusttunnel.tar.gz --strip-components=1 -C /release

FROM debian:bookworm-slim
RUN apt-get update \
    && apt-get install -y --no-install-recommends ca-certificates \
    && rm -rf /var/lib/apt/lists/*
COPY --from=release /release/trusttunnel_endpoint /usr/local/bin/trusttunnel_endpoint
COPY --from=release /release/LICENSE /usr/share/doc/trusttunnel/LICENSE
COPY --chmod=755 dist/endpoint-agent /usr/local/bin/endpoint-agent
WORKDIR /data/config
ENTRYPOINT ["/usr/local/bin/endpoint-agent"]
