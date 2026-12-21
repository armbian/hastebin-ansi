<h2 align="center">
  <a href=#><img src="https://raw.githubusercontent.com/armbian/.github/master/profile/logosmall.png" alt="Armbian logo"></a>
  <br><br>
</h2>

# Armbian Hastebin

## Purpose of This Repository

Armbian Hastebin is a lightweight pastebin server written in Go with ANSI color rendering, used by Armbian to share terminal logs and plain text. It began as a fork of [haste-server](https://github.com/shykes/haste-server) and was migrated from Node.js to Go, supporting several pluggable storage backends.

## Features

- ANSI and syntax-highlighted paste rendering
- Responsive interface with a collapsible mobile toolbar
- Random or human-readable (phonetic) paste keys
- Storage backends: filesystem, Redis, Memcached, MongoDB, PostgreSQL, S3
- Optional per-paste **delete after** lifetime, measured from creation
- Background expired-paste cleanup for the file backend
- IP-based rate limiting, Prometheus metrics, and a health endpoint
- Request-body, HTTP-header, and server timeout limits

## Built With

- **Go** (module `github.com/armbian/ansi-hastebin`, Go 1.27.5 per `go.mod`) — application code in `cmd/`, `handler/`, `config/`, and `internal/`
- **HTTP router**: [`go-chi/chi`](https://github.com/go-chi/chi) with [`go-chi/httprate`](https://github.com/go-chi/httprate) for rate limiting
- **Storage clients**: `redis/go-redis`, `bradfitz/gomemcache`, `mongo-driver/v2`, `jackc/pgx/v5`, `aws-sdk-go-v2` (S3)
- **Compression**: `klauspost/compress` (gzip, zstd)
- **Observability**: `prometheus/client_golang`, `rs/zerolog`
- **Testing**: `stretchr/testify`, `testcontainers-go` (including the MinIO module)
- **Config**: `go.yaml.in/yaml/v3`
- **Front-end assets**: native JavaScript modules and static HTML/CSS under `static/`, embedded into the binary via `static/static.go`; no frontend build step
- **Linting**: ESLint 10 with `@eslint/js` (dev-only; Node.js 24+)
- **Container image**: multi-stage `Dockerfile` (Alpine builder → `gcr.io/distroless/static:nonroot`)

## Repository Layout

```
cmd/            # application entry point (main.go)
config/        # YAML/env configuration loader
handler/       # HTTP handlers for pastes
internal/
  keygenerator/  # phonetic and random key generators
  server/        # HTTP server wiring
  storage/       # file, Redis, Memcached, MongoDB, Postgres, and S3 backends
  unsafeconv/    # internal conversion helper
static/        # embedded frontend (HTML, CSS, JS, themes, favicon, logo)
scripts/
  compress/      # migration tool for compressing existing file-backend pastes
config.yaml    # default configuration
about.md       # bundled "about" document served by the app
Dockerfile
docker-compose.yaml
```

## Quick Start

### Docker Compose

Compose runs the container as `65532:65532` via the `user` setting; the image also inherits a non-root default user from its Distroless base. Before the first start, make sure that UID owns the paste directory:

```bash
sudo mkdir -p data
sudo chown -R 65532:65532 data
docker compose up -d --build
```

The application listens on `http://localhost:7777` by default. Paste files are persisted under `./data` (see `docker-compose.yaml`).

The `environment` section in `docker-compose.yaml` lists supported overrides as commented examples. Uncomment the settings you need; environment variables take precedence over `config.yaml`.

For the file backend, `STORAGE_COMPRESSION=none`, `gzip`, or `zstd` controls newly written pastes. Existing files in all three formats remain readable. To also compress existing uncompressed pastes, back up `./data`, stop the service, and run the migration tool on the host with Go installed and write access to the data directory:

```bash
docker compose stop haste-server
go run ./scripts/compress -dir ./data -compression zstd
docker compose up -d
```

Use `-compression gzip` for gzip output. The script replaces extensionless paste files with `.zst` or `.gz` files and leaves `.expires` metadata in place. Set `STORAGE_COMPRESSION` to the desired format before restarting so new pastes use it too.

Static assets are embedded in the Go binary, so rebuild the image after changing the UI. If the browser still serves an old asset, use a hard refresh (`Ctrl+Shift+R`).

### Local Development

Go 1.27.5 or newer is required (per `go.mod`).

```bash
go run ./cmd --config config.yaml
```

Run the unit tests and security checks (unit tests do not require Docker):

```bash
go test -race ./cmd ./config ./handler ./internal/... ./scripts/... ./static
go vet ./...
go mod verify
go run golang.org/x/vuln/cmd/govulncheck@latest ./...
```

Storage integration tests use the `integration` build tag and require Docker:

```bash
go test -race -tags=integration -coverprofile=coverage.out ./...
go tool cover -func=coverage.out
```

Frontend linting uses Node.js 24+ and dev-only dependencies:

```bash
npm ci
npm run lint
```

ESLint checks production JavaScript and configuration and rejects deprecated APIs such as `execCommand` and `substr`. Node.js is not required to build or run the production application.

The frontend keeps API requests in `static/api.js`, rendering in `static/renderer.js`, and UI/navigation in `static/application.js`. Supported themes live under `static/themes/`.

Run allocation and throughput benchmarks:

```bash
go test -run '^$' -bench . -benchmem -count=6 ./handler ./internal/storage ./internal/keygenerator
```

Compare repeated runs with `benchstat before.txt after.txt`; do not treat noisy single-run timings as improvements.

## Configuration

The server reads `config.yaml` from the working directory by default. Use `--config /path/to/config.yaml` to select another file. Example:

```yaml
host: "0.0.0.0"
port: 7777
key_length: 10
max_length: 4000000 # bytes
key_generator: "phonetic" # phonetic or random
key_space: "abcdefghijklmnopqrstuvwxyz"
theme: "classic" # classic or solarized

storage:
  type: "file"
  file_path: "./data"
  compression: "none" # none, gzip, or zstd

delete_after:
  enable: true

rate_limiting:
  enable: true
  limit: 500
  window: 15 # seconds
  trusted_proxy_count: 0

logging:
  level: "info"
  colorize: true

documents:
  - key: "about"
    path: "./about.md"
```

### Main settings

| Key | Description |
|---|---|
| `host`, `port` | HTTP bind address and port. |
| `key_length` | Length of generated paste keys. |
| `key_generator` | `phonetic` or `random`. |
| `key_space` | Character set used only by the `random` generator. |
| `max_length` | Maximum paste size in bytes. |
| `theme` | `classic` or `solarized`. |
| `storage.type` | `file`, `redis`, `memcached`, `mongodb`, `postgres`, or `s3`. |
| `storage.file_path` | Directory for the file backend. |
| `storage.compression` | `none`, `gzip`, or `zstd` for new file-backend writes. |
| `delete_after.enable` | Enables the `X-Delete-After` header and the UI selector. |
| `rate_limiting.*` | Enables IP-based rate limiting over a sliding window. |
| `rate_limiting.trusted_proxy_count` | Set only behind trusted reverse proxies that rewrite client-IP headers. |
| `logging.level` | `trace`, `debug`, `info`, `warn`, `error`, `fatal`, `panic`, or `disabled`. |
| `documents` | Static key → file mappings served alongside pastes (e.g. `about`). |

See the commented `environment` block in `docker-compose.yaml` for the corresponding environment variable names.

## Usage from the Console

Upload a log file and get a shareable URL:

```bash
curl --data-binary @build.log https://paste.armbian.com/log
```

Pipe command output directly:

```bash
some-command 2>&1 | curl --data-binary @- https://paste.armbian.com/log
```

Create a paste that expires after one hour (when delete-after is enabled):

```bash
curl -H 'X-Delete-After: 1h' --data-binary @build.log https://paste.armbian.com/log
```

See `about.md` for the full end-user guide shipped with the service.

## Continuous Integration

For an overview of this repository's CI workflows and their latest status, see the Armbian CI dashboard:

<https://actions.armbian.com/?repo=hastebin-ansi>

Dependabot checks Go modules, Docker images, and GitHub Actions weekly.

## Related Links

- Public instance: <https://paste.armbian.com>
- Armbian project: <https://www.armbian.com>
- Armbian documentation: <https://docs.armbian.com>
- Upstream inspiration: <https://github.com/shykes/haste-server>

## License

Licensed under the GNU Affero General Public License v3.0. See [`LICENSE`](LICENSE) for the full text.

Original Haste code by John Crepezzi; original key design by Brian Dawson. Adapted and maintained for Armbian Paste by the Armbian Community.
