FROM --platform=$BUILDPLATFORM golang:1.24-alpine AS builder

WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download

COPY . .

ARG TARGETOS=linux
ARG TARGETARCH
ARG VERSION=dev
ARG COMMIT=none

RUN CGO_ENABLED=0 GOOS=${TARGETOS} GOARCH=${TARGETARCH} \
    go build -trimpath \
    -ldflags="-s -w -X github.com/yellowdking/easytier-hub/cmd.Version=${VERSION} -X github.com/yellowdking/easytier-hub/cmd.Commit=${COMMIT}" \
    -o /out/easytier-hub .

FROM --platform=$BUILDPLATFORM alpine:3.21 AS easytier

RUN apk add --no-cache curl unzip

ARG TARGETARCH
ARG EASYTIER_VERSION=v2.7.2

RUN set -eu; \
    case "${TARGETARCH}" in \
      amd64) ET_ARCH="x86_64" ;; \
      arm64) ET_ARCH="aarch64" ;; \
      *) echo "unsupported arch: ${TARGETARCH}" >&2; exit 1 ;; \
    esac; \
    ASSET="easytier-linux-${ET_ARCH}-${EASYTIER_VERSION}.zip"; \
    BASE="https://github.com/EasyTier/EasyTier/releases/download/${EASYTIER_VERSION}"; \
    mkdir -p /tmp/et /out; \
    curl -fsSL "${BASE}/${ASSET}" -o "/tmp/et/${ASSET}"; \
    curl -fsSL "${BASE}/SHA256SUMS" -o /tmp/et/SHA256SUMS; \
    EXPECTED="$(awk -v f="${ASSET}" '$2 == f || $2 == "*"f {print $1}' /tmp/et/SHA256SUMS | head -n 1)"; \
    ACTUAL="$(sha256sum "/tmp/et/${ASSET}" | awk '{print $1}')"; \
    if [ -n "${EXPECTED}" ] && [ "${ACTUAL}" != "${EXPECTED}" ]; then \
      echo "SHA256 mismatch: expected ${EXPECTED}, got ${ACTUAL}" >&2; exit 1; \
    fi; \
    unzip -q -j "/tmp/et/${ASSET}" "*/easytier-core" "*/easytier-cli" -d /out; \
    chmod 0755 /out/easytier-core /out/easytier-cli

FROM alpine:3.21

RUN apk add --no-cache ca-certificates iproute2 iptables tzdata

COPY --from=builder /out/easytier-hub /usr/local/bin/easytier-hub
COPY --from=easytier /out/easytier-core /opt/easytier/bin/easytier-core
COPY --from=easytier /out/easytier-cli /opt/easytier/bin/easytier-cli

RUN ln -sf /usr/local/bin/easytier-hub /usr/local/bin/ethub \
    && mkdir -p /etc/easytier-hub/instances /run/easytier-hub /var/log/easytier-hub

ENV EASYTIER_HUB_BACKEND=supervisor

VOLUME ["/etc/easytier-hub"]

ENTRYPOINT ["/usr/local/bin/easytier-hub"]
CMD ["serve"]
