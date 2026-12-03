# scc binary'si: api, migrate ve healthcheck komutlarini tasir.
FROM golang:1.27.4 AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
# Yalnizca Go kaynaklari: frontend degisince bu katman yeniden derlenmez.
COPY cmd ./cmd
COPY internal ./internal
COPY migrations ./migrations
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/scc ./cmd/scc

# Calisma imaji: shell ve paket yoneticisi yok, root olmayan kullanici.
FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/scc /scc
USER nonroot:nonroot
ENTRYPOINT ["/scc"]
CMD ["api"]
