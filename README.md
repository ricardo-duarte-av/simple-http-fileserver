# simple-http-fileserver

A small, fast HTTP file server written in Go that shares one or more
directories for download through a clean web UI.

- **Multiple shares**: each configured directory appears as a top-level folder.
- **Modern, light web UI**: vanilla JS + CSS (~20 KB total, no build step, no
  CDN), embedded in the binary. Light/dark theme, sorting, filtering,
  multi-select (click, Shift-click ranges, Ctrl/⌘-A, Esc to clear).
- **Streaming ZIP**: download a whole folder or any selection as a `.zip`.
  The archive is generated on the fly and written directly to the client:
  nothing is buffered in RAM or written to disk (a 3 GB archive streams
  with ~12 MB RSS). ZIP64 is used automatically for files > 4 GB.
- **Resumable single-file downloads** (HTTP Range).
- **Safe by default**: path traversal and symlinks escaping a share are
  rejected, dotfiles are hidden, downloads are served with a sandbox CSP.
- Single static binary, ~9 MB distroless container image, runs as non-root.

## Configuration

`config.yaml`:

```yaml
listen:
  address: 0.0.0.0
  port: 8080
title: Files
show_hidden: false
zip:
  compression: deflate   # or "store" (no compression, fastest for media)
  level: 5               # 1..9
shares:
  - name: Public         # optional, defaults to the directory name
    path: /data/public
  - name: Media
    path: /data/media
```

The config path is `config.yaml` by default; override it with
`-config /path/config.yaml` or the `FILESERVER_CONFIG` env var.

## Run

```sh
go run . -config config.yaml
```

### Docker Compose

Edit the volume mounts in `docker-compose.yaml` so each host directory is
mounted under `/data/...`, and point `shares:` in `config.yaml` at those
in-container paths. Then:

```sh
docker compose up -d           # pulls ghcr.io/ricardo-duarte-av/simple-http-fileserver
docker compose up -d --build   # or build locally
```

The container runs as a non-root user; set `user:` in the compose file to
a uid/gid that can read your shared directories.

## HTTP API

| Endpoint | Description |
| --- | --- |
| `GET /api/list?path=/share/dir` | JSON directory listing |
| `GET /dl/share/dir/file` | Download a file (Range supported) |
| `GET /zip?path=/share/dir` | Stream the whole directory as ZIP |
| `POST /zip` (`path`, `name`…) | Stream selected entries of `path` as ZIP |
| `GET /healthz` | Liveness probe |

## CI

`.github/workflows/docker.yml` runs `go vet` and `go test` on every push,
then builds a multi-arch (amd64/arm64) image and pushes it to GHCR, tagged
with the branch name, the short SHA, semver for `v*` tags, and `latest` on
the default branch.
