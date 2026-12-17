ARG NODE_VERSION=22.23.1
ARG GO_VERSION=1.26.0
ARG POSTGRES_VERSION=16.16

FROM node:${NODE_VERSION}-bookworm-slim@sha256:6c74791e557ce11fc957704f6d4fe134a7bc8d6f5ca4403205b2966bd488f6b3 AS web-build
WORKDIR /src
COPY web/package.json web/package-lock.json ./
RUN npm ci
COPY web/ ./
RUN npm run build

FROM golang:${GO_VERSION}-bookworm@sha256:2a0ba12e116687098780d3ce700f9ce3cb340783779646aafbabed748fa6677c AS go-build
WORKDIR /src
ENV GOPROXY=https://proxy.golang.org,direct
COPY go.mod go.sum ./
RUN go mod download
COPY cmd/ ./cmd/
COPY internal/ ./internal/
ARG VERSION=0.4.1
ARG REVISION=unknown
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags "-s -w -X main.version=${VERSION} -X main.revision=${REVISION}" -o /out/forteria-server ./cmd/server && \
    CGO_ENABLED=0 GOOS=linux go build -trimpath -o /out/forteriactl ./cmd/forteriactl

FROM gitlab/gitlab-ce@sha256:e77539eb7fdda954ae9abee29c893656b3e9978e123765bab4c409e742a1bc1e AS upstream-artifacts
RUN test -x /opt/gitlab/embedded/bin/gitaly && test -x /opt/gitlab/embedded/bin/gitlab-workhorse

FROM postgres:${POSTGRES_VERSION}-trixie@sha256:ce81150802644ddfac1db4da9e63be6f2a3818aa6ee98a7a28838aeea65dc37a AS runtime
ARG VERSION=0.4.1
ARG REVISION=unknown
ARG GITLAB_CE_BASELINE=19.6.3
ARG S6_OVERLAY_VERSION=3.2.1.0
ENV DEBIAN_FRONTEND=noninteractive \
    PATH="/command:/usr/lib/postgresql/16/bin:/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin" \
    LD_LIBRARY_PATH="/opt/forteria/lib" \
    FORTERIA_HTTP_ADDR="127.0.0.1:8081" \
    FORTERIA_DATABASE_URL="postgres://forteria@localhost:5432/forteria?host=/var/lib/forteria/run/postgresql&sslmode=disable" \
    FORTERIA_GITALY_SOCKET="/var/lib/forteria/run/gitaly.socket" \
    FORTERIA_GITALY_TOKEN_FILE="/etc/forteria/secrets/gitaly_token" \
    FORTERIA_WORKHORSE_HEALTH_SOCKET="/var/lib/forteria/run/workhorse-health.socket" \
    FORTERIA_WORKHORSE_SECRET_FILE="/etc/forteria/secrets/workhorse.secret" \
    FORTERIA_SHELL_SECRET_FILE="/etc/forteria/secrets/shell_token" \
    FORTERIA_DEPENDENCY_TIMEOUT="2s" \
    FORTERIA_SHUTDOWN_TIMEOUT="15s" \
    FORTERIA_RECONCILE_INTERVAL="5s" \
    GIT_CEILING_DIRECTORIES="/"
RUN apt-get update && apt-get install -y --no-install-recommends \
      ca-certificates curl git nginx openssl xz-utils && \
    rm -rf /var/lib/apt/lists/* && \
    groupadd --system git && \
    useradd --system --gid git --home-dir /var/lib/forteria git && \
    usermod -a -G git www-data
RUN arch="$(uname -m)" && \
    curl --fail --location --silent --show-error \
      "https://github.com/just-containers/s6-overlay/releases/download/v${S6_OVERLAY_VERSION}/s6-overlay-noarch.tar.xz" \
      -o /tmp/s6-noarch.tar.xz && \
    echo "42e038a9a00fc0fef70bf0bc42f625a9c14f8ecdfe77d4ad93281edf717e10c5  /tmp/s6-noarch.tar.xz" | sha256sum -c - && \
    curl --fail --location --silent --show-error \
      "https://github.com/just-containers/s6-overlay/releases/download/v${S6_OVERLAY_VERSION}/s6-overlay-${arch}.tar.xz" \
      -o /tmp/s6-arch.tar.xz && \
    case "$arch" in \
      x86_64) arch_sha256="8bcbc2cada58426f976b159dcc4e06cbb1454d5f39252b3bb0c778ccf71c9435" ;; \
      aarch64) arch_sha256="c8fd6b1f0380d399422fc986a1e6799f6a287e2cfa24813ad0b6a4fb4fa755cc" ;; \
      *) echo "unsupported architecture: $arch" >&2; exit 1 ;; \
    esac && \
    echo "$arch_sha256  /tmp/s6-arch.tar.xz" | sha256sum -c - && \
    tar -C / -Jxpf /tmp/s6-noarch.tar.xz && \
    tar -C / -Jxpf /tmp/s6-arch.tar.xz && \
    rm -f /tmp/s6-*.tar.xz
COPY --from=go-build /out/forteria-server /usr/local/bin/forteria-server
COPY --from=go-build /out/forteriactl /usr/local/bin/forteriactl
COPY --from=web-build /src/dist/ /opt/forteria/web/
COPY --from=upstream-artifacts /opt/gitlab/embedded/bin/gitaly /usr/local/bin/gitaly
COPY --from=upstream-artifacts /opt/gitlab/embedded/bin/gitlab-workhorse /usr/local/bin/gitlab-workhorse
COPY --from=upstream-artifacts /opt/gitlab/embedded/lib/libiconv.so.2.6.0 /opt/forteria/lib/libiconv.so.2.6.0
RUN ln -s libiconv.so.2.6.0 /opt/forteria/lib/libiconv.so.2 && \
    ln -s /opt/forteria/lib/libiconv.so.2 /usr/local/lib/libiconv.so.2 && \
    ldconfig
COPY migrations/ /opt/forteria/migrations/
COPY licenses/ /opt/forteria/licenses/
COPY deploy/docker/forteria-entrypoint /usr/local/bin/forteria-entrypoint
COPY deploy/docker/gitaly.toml /opt/forteria/config/gitaly.toml
COPY deploy/docker/workhorse.toml /opt/forteria/config/workhorse.toml
COPY deploy/docker/s6-rc.d/ /etc/s6-overlay/s6-rc.d/
COPY deploy/nginx/nginx.conf /etc/nginx/nginx.conf
RUN chmod 0755 /usr/local/bin/forteria-entrypoint && \
    find /etc/s6-overlay/s6-rc.d -name run -type f -exec chmod 0755 {} + && \
    mkdir -p /etc/forteria /var/lib/forteria/run && \
    nginx -t
LABEL org.opencontainers.image.title="Forteria" \
      org.opencontainers.image.description="Forteria all-in-one technical foundation" \
      org.opencontainers.image.version="${VERSION}" \
      org.opencontainers.image.revision="${REVISION}" \
      org.opencontainers.image.source="https://github.com/forteria/forteria" \
      dev.forteria.gitlab-ce-baseline="${GITLAB_CE_BASELINE}"
VOLUME ["/etc/forteria", "/var/lib/forteria"]
EXPOSE 8080
STOPSIGNAL SIGTERM
HEALTHCHECK --interval=10s --timeout=4s --start-period=90s --retries=12 \
  CMD curl --fail --silent --show-error http://127.0.0.1:8080/health/ready >/dev/null || exit 1
ENTRYPOINT ["/usr/local/bin/forteria-entrypoint"]
