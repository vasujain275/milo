# syntax=docker/dockerfile:1

FROM golang:1.25-bookworm AS build

WORKDIR /src/api

COPY api/go.mod api/go.sum ./
RUN go mod download

COPY api/ ./
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/milo ./cmd

FROM debian:bookworm-slim AS runtime

RUN apt-get update \
    && apt-get install -y --no-install-recommends ca-certificates curl tzdata \
    && rm -rf /var/lib/apt/lists/*

RUN useradd --system --create-home --uid 10001 milo
WORKDIR /app
COPY --from=build /out/milo /usr/local/bin/milo

USER milo
EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/milo"]
