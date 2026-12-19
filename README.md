<h2 align="center">
  <a href=#><img src="https://raw.githubusercontent.com/armbian/.github/master/profile/logosmall.png" alt="Armbian logo"></a>
  <br><br>
</h2>

# Armbian Hastebin

## Purpose of This Repository

Armbian Hastebin is a lightweight pastebin server written in Go with ANSI color rendering. It began as a fork of [haste-server](https://github.com/shykes/haste-server), was migrated from Node.js to Go, and supports several storage backends for saving pastes.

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

- **Go** (`go.mod` module `github.com/armbian/ansi-hastebin`, targeting Go 1.27.5) — application code in `cmd/`, `handler/`, `config/`, and `internal/`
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

### Local development

Go 1.27.5 or newer is required (per `go.mod`).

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

Storage integration tests use the `integration` build tag and require Docker. Coverage is scoped to application packages so Go files shipped in `node_modules` do not distort the report:

```bash
go test -race -tags=integration -coverprofile=coverage.out ./cmd ./config ./handler ./internal/... ./scripts/... ./static
go tool cover -func=coverage.out
```

CI reads the Go version from `go.mod`. GitHub Actions use explicit version tags, and Dependabot checks Go modules, Docker images, and CI actions weekly. The `x/crypto` version includes the upstream fix for [GO-2026-5932](https://pkg.go.dev/vuln/GO-2026-5932).

Frontend linting uses Node.js 24+ and development-only dependencies:

```bash
npm ci
npm run lint
```

ESLint checks production JavaScript and configuration, and rejects deprecated APIs such as `execCommand` and `substr`. CI runs the same lint command. Node.js is not needed to build or run the production application. The editor uses `setRangeText` with bounded undo/redo history stored as changed ranges.

The frontend keeps API requests in `api.js`, rendering in `renderer.js`, and UI/navigation in `application.js`. Existing extensionless links use ANSI rendering; unsupported languages or an unavailable highlighter fall back to plain text. A slow highlighter never blocks the editor; supported syntax is applied when it becomes available. Saved documents use the same renderer as reloaded documents. Auto-detection is skipped above 100,000 characters to avoid blocking on large logs. Standard ANSI background colors remain disabled to preserve the paste theme.

Run allocation and throughput benchmarks:

```bash
go test -run '^$' -bench . -benchmem -count=6 ./handler ./internal/storage ./internal/keygenerator
```

HTTP benchmarks cover create, raw, JSON, and log routes with 1 KiB, 64 KiB, and 4 MiB payloads. File benchmarks cover compression and cleanup scans over live pastes. S3 benchmarks use a local HTTP server and report requests per read without requiring Docker. Compare repeated runs with `benchstat before.txt after.txt`; do not treat noisy single-run timings as improvements.

Zstd reuses encoders through `sync.Pool` and shares a concurrency-safe bulk decoder to avoid per-request setup; returned data remains owned by each caller. Existing streaming-compressed files remain readable. S3 reads use the metadata already returned by GET instead of sending an extra HEAD request.

Fixed delete-after deadlines are enforced on reads and are not refreshed by access. File cleanup keeps unread expired data inaccessible even before the next sweep. The file backend writes files directly without a global storage lock; keys are exposed after writing completes. It assumes one cleanup worker and no concurrent overwrites or reuse of the same key. A read that passed the deadline check may finish while that paste expires; a read racing deletion may return not found. Redis and Memcached records created by older versions lack the new fixed-expiry marker; when global sliding expiration is enabled, those existing records may retain legacy refresh behavior until they expire or are rewritten.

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
theme: "solarized" # solarized or classic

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
| `max_length` | Maximum accepted paste-body size in bytes. |
| `theme` | Frontend theme: `solarized` (default, as on paste.armbian.com) or `classic` (the original ansi-hastebin look: black background, GitHub Dark highlighting, Fira Code font loaded from jsdelivr, hastebin logo). |
| `expiration` | Default backend TTL in seconds. `0` disables it. |
| `documents` | Permanent static documents loaded at startup. |

### Storage settings

Supported `storage.type` values: `file`, `redis`, `memcached`, `mongodb`, `postgres`, and `s3`.

| Field | Used by |
|---|---|
| `file_path` | `file` |
| `compression` | `file`; `none`, `gzip`, or `zstd` |
| `host`, `port` | Redis, Memcached, MongoDB, PostgreSQL, and S3 endpoint |
| `username`, `password` | Redis, MongoDB, PostgreSQL, and S3 |
| `database` | MongoDB and PostgreSQL |
| `bucket`, `aws_region` | S3 |

The PostgreSQL table and required migrations are created during startup.

### Rate limiting and proxies

`trusted_proxy_count: 0` is the safe default: the rate-limit key uses the direct TCP peer IP and ignores client-provided `X-Forwarded-For` headers.

If the service is behind a known number of trusted reverse proxies (for example one Nginx or Traefik proxy):

```yaml
rate_limiting:
  trusted_proxy_count: 1
```

Only configure this when those proxies reliably overwrite and forward client-IP headers.

### Environment variables

Most YAML values can be overridden with environment variables:

```text
HOST, PORT, KEY_LENGTH, MAX_LENGTH, STATIC_MAX_AGE
RECOMPRESS_STATIC_ASSETS
KEY_GENERATOR
THEME
STORAGE_TYPE, STORAGE_HOST, STORAGE_PORT, STORAGE_USERNAME,
STORAGE_PASSWORD, STORAGE_DATABASE, STORAGE_BUCKET,
STORAGE_AWS_REGION, STORAGE_FILE_PATH, STORAGE_COMPRESSION
LOGGING_LEVEL, LOGGING_COLORIZE
RATE_LIMITING_ENABLE, RATE_LIMITING_LIMIT, RATE_LIMITING_WINDOW,
RATE_LIMITING_TRUSTED_PROXY_COUNT
DELETE_AFTER_ENABLE
```

Additional static documents can be added as `DOCUMENTS_<key>=<path>`.

## API

| Operation | Endpoint | Response |
|---|---|---|
| Create a paste | `POST /documents` | `{ "key": "...", "expires_at": "..." }` |
| Haste-client-compatible upload | `PUT /log` or `POST /log` | Direct URL |
| Read a paste | `GET /documents/{key}` | `{ "key": "...", "data": "..." }` |
| Read raw content | `GET /raw/{key}` | `text/plain` |
| Health check | `GET /health` | `200 OK` |
| Metrics | `GET /metrics` | Prometheus metrics |

Paste creation accepts a plain-text request body or a `multipart/form-data` request with a `data` field.

### Delete after

Enable the feature with `delete_after.enable: true`. API clients can provide an `X-Delete-After` header:

```bash
curl -X POST http://localhost:7777/documents \
  -H 'Content-Type: text/plain' \
  -H 'X-Delete-After: 1h' \
  --data 'temporary paste'
```

The value uses Go duration syntax: `10m`, `1h`, `24h`, or `168h`. The maximum is 30 days. `never`, or omitting the header, creates a permanent paste.

- Redis and Memcached use native TTL support.
- MongoDB uses a TTL index.
- PostgreSQL stores a fixed expiry timestamp.
- The file backend stores `.expires` metadata and cleans expired pastes at startup and every 10 minutes.
- S3 stores expiry metadata and deletes an expired object when it is read. Configure an S3 bucket lifecycle policy to remove expired objects that are never read.

When `delete_after.enable: false`, the UI selector is hidden and API requests with `X-Delete-After` return `403`.

## Repository Layout

```text
cmd/                    # Application entry point (main.go)
config/                 # YAML/env configuration loader
handler/                # HTTP handlers for documents
internal/keygenerator/  # Random and phonetic key generators
internal/server/        # HTTP server wiring
internal/storage/       # Backends: file, redis, memcached, mongodb, postgres, s3
internal/unsafeconv/    # Internal conversion helper
static/                 # Embedded UI assets (HTML/CSS/JS/images)
scripts/compress/       # Auxiliary Go tool
Dockerfile
docker-compose.yaml
config.yaml
about.md
```

## Continuous Integration

For an overview of this repository's CI workflows and their current status, see the Armbian CI dashboard:

<https://actions.armbian.com/?repo=hastebin-ansi>

## License

Licensed under the **GNU Affero General Public License v3.0**. See [`LICENSE`](LICENSE) for the full text.

## Related Links

- Armbian: <https://www.armbian.com>
- Armbian documentation: <https://docs.armbian.com>
- Upstream inspiration: [haste-server](https://github.com/shykes/haste-server), [haste-client](https://github.com/seejohnrun/haste-client)
