FROM node:24.22.1-bookworm-slim AS assets
WORKDIR /src
COPY package.json package-lock.json ./
RUN npm ci --no-audit --no-fund
COPY vite.config.ts tsconfig.json ./
COPY resources/ resources/
COPY public/favicon.ico public/
RUN npm run build:ssr \
    && test ! -e public/hot \
    && find public/build bootstrap/ssr -type f -name '*.map' -delete \
    && mkdir -p /out/licenses \
    && find node_modules -type f \( -iname 'license*' -o -iname 'notice*' -o -iname 'copying*' \) \
       -exec cp --parents -t /out/licenses {} +

FROM golang:1.27.4-bookworm AS build
WORKDIR /src
ENV CGO_ENABLED=0 GOTOOLCHAIN=local
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN go build -trimpath -buildvcs=false -o /out/retepromo . \
    && mkdir -p /out/licenses/dependencies \
    && cp "$(go env GOROOT)/LICENSE" /out/licenses/go.LICENSE \
    && cd "$(go env GOMODCACHE)" \
    && find . -path './cache' -prune -o \
       -type f \( -iname 'license*' -o -iname 'notice*' -o -iname 'copying*' \) \
       -exec cp --parents -t /out/licenses/dependencies {} +

FROM node:24.22.1-bookworm-slim
RUN apt-get update \
    && apt-get install -y --no-install-recommends ca-certificates curl openssl tzdata \
    && rm -rf /var/lib/apt/lists/* \
    && groupadd --gid 10001 retepromo \
    && useradd --uid 10001 --gid retepromo --no-create-home --shell /usr/sbin/nologin retepromo \
    && install -d -m 0700 -o retepromo -g retepromo /data
WORKDIR /opt/retepromo
COPY --from=build /out/retepromo /usr/local/bin/retepromo
COPY --from=assets /src/public/ public/
COPY --from=assets /src/bootstrap/ssr/ bootstrap/ssr/
COPY --chmod=755 docker/demo/shop /usr/local/bin/demo-shop
COPY package.json ./
COPY LICENSE.md /usr/share/doc/retepromo/LICENSE.md
COPY --from=build /out/licenses/ /usr/share/doc/retepromo/go/
COPY --from=assets /out/licenses/ /usr/share/doc/retepromo/npm/
USER 10001:10001
ENTRYPOINT ["/usr/local/bin/demo-shop"]
CMD ["serve"]
