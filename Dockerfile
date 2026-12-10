# scc binary'si (api, worker, migrate, seed, healthcheck) ve mock provider.
FROM golang:1.27.4 AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
# Yalnizca Go kaynaklari: frontend degisince bu katman yeniden derlenmez.
COPY cmd ./cmd
COPY internal ./internal
COPY migrations ./migrations
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/scc ./cmd/scc && \
    CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/mockprovider ./cmd/mockprovider && \
    mkdir -p /out/mockstate

# Calisma imaji: shell ve paket yoneticisi yok, root olmayan kullanici.
FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/scc /scc
COPY --from=build /out/mockprovider /mockprovider
# Mock provider'in idempotency kaydi (D77). Volume ilk baglanirken bu dizinin
# sahipligini alir; nonroot kullanici yazabilir.
COPY --from=build --chown=65532:65532 /out/mockstate /var/lib/mockprovider
USER nonroot:nonroot
ENTRYPOINT ["/scc"]
CMD ["api"]
