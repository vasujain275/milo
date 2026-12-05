# syntax=docker/dockerfile:1

FROM golang:1.25.5-bookworm@sha256:d9132cce84391efab786495288756d60e1da215b1f94e87860aeefc3d4c45b6d AS build

WORKDIR /src/api

COPY api/go.mod api/go.sum ./
RUN go mod download

COPY api/ ./
COPY VERSION /src/VERSION
RUN SIMKL_APP_VERSION=$(cat /src/VERSION) && CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w -X github.com/vasujain275/milo/internal/auth.simklAppVersion=${SIMKL_APP_VERSION}" -o /out/milo ./cmd

FROM debian:bookworm-slim@sha256:e67eeead736ff7bbe258ef088bff683635c561b1fcfefad0806c1df4ab49ce0e AS runtime

RUN apt-get update \
    && apt-get install -y --no-install-recommends ca-certificates curl tzdata \
    && rm -rf /var/lib/apt/lists/*

RUN useradd --system --create-home --uid 10001 milo
WORKDIR /app
COPY --from=build /out/milo /usr/local/bin/milo

USER milo
EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/milo"]
