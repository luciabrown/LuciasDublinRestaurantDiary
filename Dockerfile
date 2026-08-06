# --- build stage ---
FROM golang:1.22-bookworm AS build
WORKDIR /src
COPY go.mod go.sum* ./
RUN go mod download
COPY . .
# CGO is required for the mattn/go-sqlite3 driver (used only for local file:
# DSNs). In production DATABASE_URL points at Turso (libsql://...), which
# never touches CGO at all.
RUN CGO_ENABLED=1 GOOS=linux go build -o /out/server ./cmd/server

# --- run stage ---
FROM debian:bookworm-slim
RUN apt-get update && apt-get install -y --no-install-recommends ca-certificates \
    && rm -rf /var/lib/apt/lists/*
RUN useradd -m appuser
COPY --from=build /out/server /server
USER appuser
EXPOSE 8080
ENTRYPOINT ["/server"]