<h2 align="center">
  <a href=#><img src="https://raw.githubusercontent.com/armbian/.github/master/profile/logosmall.png" alt="Armbian logo"></a>
  <br><br>
</h2>

# Armbian Hastebin

## Purpose of This Repository

Armbian Hastebin is a lightweight pastebin server written in Go with ANSI color rendering. It began as a fork of [haste-server](https://github.com/shykes/haste-server), was migrated from Node.js to Go, and supports several storage backends for persisting pastes. It powers [paste.armbian.com](https://paste.armbian.com).

## Features

- ANSI and syntax-highlighted paste rendering
- Responsive interface with a collapsible mobile toolbar
- Random or human-readable (phonetic) paste keys
- Filesystem, Redis, Memcached, MongoDB, PostgreSQL, and S3 storage backends
- Optional per-paste **delete after** lifetime
- Background expired-paste cleanup for the file backend
- IP-based rate limiting, Prometheus metrics, and a health endpoint
- Request-body, HTTP-header, and server timeout limits

## Built With

- **Go** (`go.mod` module `github.com/armbian/ansi-hastebin`, targeting Go 1.27.4) — application code lives in `cmd/`, `handler/`, `config/`, and `internal/`
- **HTTP router**: [`go-chi/chi`](https://github.com/go-chi/chi) with [`go-chi/httprate`](https://github.com/go-chi/httprate) for rate limiting
- **Storage clients**: `redis/go-redis`, `bradfitz/gomemcache`, `mongo-driver`, `jackc/pgx`, `aws-sdk-go-v2` (S3)
- **Compression**: `klauspost/compress` (gzip, zstd)
- **Observability**: `prometheus/client_golang`, `rs/zerolog`
- **Testing**: `stretchr/testify`, `testcontainers-go` (including the MinIO module)
- **Config**: `go.yaml.in/yaml/v3`
- **Front-end assets**: native JavaScript modules and static HTML/CSS under `static/`, embedded into the binary via `static/static.go`; no jQuery or frontend build step
- **Container**: multi-stage `Dockerfile` (Alpine builder → `gcr.io/distroless/static:nonroot`)

## Quick Start

### Docker Compose

Compose sets the container UID/GID to `65532:65532` through `user`. Adjust that value for your deployment and match the paste directory ownership. The image also inherits a non-root default user from its Distroless base. Before the first start, or when upgrading an existing root-run container, give the configured user access to the paste directory:

```bash
sudo mkdir -p data
sudo chown -R 65532:65532 data
docker compose up -d --build
```

The application listens on `http://localhost:7777` by default. Paste files are persisted under `./data` (see `docker-compose.yaml`).

The `environment` section in `docker-compose.yaml` lists supported overrides as commented examples. Uncomment the settings you need; environment variables take precedence over `config.yaml`.

For file storage, `STORAGE_COMPRESSION=none`, `gzip`, or `zstd` controls newly written pastes. Existing files in all three formats remain readable. To also compress existing uncompressed pastes, back up `./data`, stop the service, and run the migration tool on the host with Go installed and write access to the data directory:

```bash
docker compose stop haste-server
go run ./scripts/compress -dir ./data -compression zstd
docker compose up -d
```

Use `-compression gzip` for gzip output. The script replaces extensionless paste files with `.zst` or `.gz` files and leaves `.expires` metadata in place. Set `STORAGE_COMPRESSION` to the desired format before restarting so new pastes use it too.

Static assets are embedded in the Go binary, so rebuild the image after changing the UI. If the browser still serves an old JavaScript or CSS asset, use a hard refresh (`Ctrl+Shift+R`).

### Local Development

Go 1.27.4 or newer is required (per `go.mod`).

```bash
go run ./cmd --config config.yaml
```

Run the unit tests and security checks (unit tests do not require Docker):

```bash
go test -race ./cmd ./config ./handler ./internal/... ./scripts/... ./static
go vet ./...
go mod verify
go run golang.org/x/vuln/cmd/govulncheck@v1.10.0 ./...
```

Storage integration tests use the `integration` build tag and require Docker:

```bash
go test -race -tags=integration -coverprofile=coverage.out ./cmd ./config ./handler ./internal/... ./scripts/... ./static
go tool cover -func=coverage.out
```

Frontend linting uses Node.js 24+ and development-only dependencies:

```bash
npm ci
npm run lint
```

ESLint checks production JavaScript and configuration, and rejects deprecated APIs such as `execCommand` and `substr`. Node.js is not needed to build or run the production application.

The frontend keeps API requests in `static/api.js`, rendering in `static/renderer.js`, and UI/navigation in `static/application.js`. Existing extensionless links use ANSI rendering; unsupported languages or an unavailable highlighter fall back to plain text. A slow highlighter never blocks the editor. Auto-detection is skipped above 100,000 characters to avoid blocking on large logs. Standard ANSI background colors remain disabled to preserve the paste theme.

Run allocation and throughput benchmarks:

```bash
go test -run '^$' -bench . -benchmem -count=6 ./handler ./internal/storage ./internal/keygenerator
```

HTTP benchmarks cover create, raw, JSON, and log routes with 1 KiB, 64 KiB, and 4 MiB payloads. File benchmarks cover compression and cleanup scans. S3 benchmarks use a local HTTP server and do not require Docker. Compare repeated runs with `benchstat before.txt after.txt`.

Zstd reuses encoders through `sync.Pool` and shares a concurrency-safe bulk decoder; returned data remains owned by each caller. S3 reads use the metadata already returned by GET instead of sending an extra HEAD request.

Fixed delete-after deadlines are enforced on reads and are not refreshed by access. File cleanup keeps unread expired data inaccessible even before the next sweep. The file backend writes files directly without a global storage lock and assumes a single cleanup worker with no concurrent overwrites. Redis and Memcached records created by older versions lack the new fixed-expiry marker and, with global sliding expiration enabled, may retain legacy refresh behavior until they expire or are rewritten.

## Configuration

The server reads `config.yaml` from the working directory by default. Use `--config /path/to/config.yaml` to select another file.

Example:

```yaml
host: "0.0.0.0"
port: 7777
key_length: 10
max_length: 4000000 # bytes
key_generator: "phonetic" # phonetic or random
key_space: "abcdefghijklmnopqrstuvwxyz"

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

### Main Settings

| Key | Description |
|---|---|
| `host`, `port` | HTTP bind address and port. |
| `key_length` | Length of generated paste keys. |
| `key_generator` | `phonetic` or `random`. |
| `key_space` | Character set used only by the `random` generator. |
| `max_length` | Maximum accepted paste-body size in bytes. |
| `storage.type` | One of `file`, `redis`, `memcached`, `mongodb`, `postgres`, `s3`. |
| `storage.file_path` | Directory for the `file` backend. |
| `storage.compression` | `none`, `gzip`, or `zstd` for newly written file pastes. |
| `delete_after.enable` | Honor per-paste `X-Delete-After` lifetimes. |
| `rate_limiting.*` | Enable and tune IP-based rate limiting. |
| `logging.level` | zerolog level: `trace`, `debug`, `info`, `warn`, `error`, `fatal`, `panic`, `disabled`. |
| `documents` | Static documents served at `/<key>` (see `about.md`). |

Environment variables such as `STORAGE_TYPE`, `STORAGE_FILE_PATH`, `STORAGE_COMPRESSION`, `RATE_LIMITING_LIMIT`, `LOGGING_LEVEL`, and `DOCUMENTS_<key>` override the YAML file; see `docker-compose.yaml` for the full set of supported keys.

## Usage

Upload a log file and receive a shareable URL:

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

See [`about.md`](about.md) for end-user documentation and keyboard shortcuts.

## Repository Layout

```
cmd/              Application entry point (main.go)
config/           Configuration loading and tests
handler/          HTTP handlers for documents
internal/
  keygenerator/   Random and phonetic key generators
  server/         HTTP server wiring
  storage/        File, Redis, Memcached, MongoDB, Postgres, S3 backends
  unsafeconv/     Internal string/byte conversion helpers
scripts/compress/ Offline migration tool for existing file pastes
static/           Embedded frontend (HTML, CSS, JS, images)
Dockerfile        Multi-stage build to a Distroless image
docker-compose.yaml  Example deployment
config.yaml       Default configuration
about.md          User-facing help document
```

## Continuous Integration

Build, test, lint, and image-publishing workflows run on GitHub Actions. For an up-to-date overview of this repository's pipelines, see:

<https://actions.armbian.com/?repo=hastebin-ansi>

## License

Licensed under the GNU Affero General Public License v3.0. See [LICENSE](LICENSE).

Original Haste code by John Crepezzi; original key design by Brian Dawson. Adapted and maintained for Armbian Paste by the Armbian Community.

## Related Links

- Armbian website: <https://www.armbian.com>
- Armbian documentation: <https://docs.armbian.com>
- Public instance: <https://paste.armbian.com>
