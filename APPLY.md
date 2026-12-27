# Applying the 3x-ui implementation

Copy the `internal/` directory and `config.toml` into the repository, preserving paths. The existing `internal/panel/panel.go` interface is intentionally not replaced.

The adapter uses only the Go standard library; no new module dependency is required. Run:

```sh
gofmt -w internal/config/config.go internal/panel/xui
go test ./...
```

Configure `[panel]` in `config.toml`. Use the API token from 3x-ui **Settings → Security → API Token** and the numeric inbound ID to which new device clients should be attached.
