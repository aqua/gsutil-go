# developer information for gsutil-go

This project implements a Go-based partial replacement for `gsutil cp`.

## Code Layout

- **`client.go`**: Defines the `StorageClient` interface and wraps the official `cloud.google.com/go/storage` library. This abstraction permits GCS actions to be mocked during unit tests.
- **`url.go`**: Defines the `URL` struct, representing both local filesystems and GCS. Includes helpers for detecting directories/prefixes (`IsDirectory`) and handling paths.
- **`copy.go`**: The core execution engine. Handles wildcard globbing, mapping source hierarchies to destination names (following Linux `cp` rules), and file transfer orchestration.
- **`copy_test.go`**: Unit tests utilizing an in-memory `mockClient` implementation.
- **`cmd/gsutil/main.go`**: Entrypoint, parses CLI options (`-e`, `-n`, `-r`, `-R`), and lazily initializes the storage client only if GCS operations are actually required.

## Key Design Principles

1. **Lazy GCS Client Initialization**: The GCS client is only instantiated when a GCS URL (`gs://`) is present in the source or destination inputs. This enables credential-free local-to-local copy operations.
2. **Wildcard Expansion**:
   - GCS: `expandGCSWildcard` handles glob characters (`*`, `?`, `[`). Non-recursive searches (wildcards only in the final segment) list with delimiter `/` for performance. Recursive directory wildcards list without a delimiter.
   - Local: standard `filepath.Glob` is used.
3. **Naming Logic**: Consistent with Linux `cp`. If the destination is an existing directory, sources are copied inside it (using their base component). If the destination does not exist, the source contents are mapped directly.

## Development Commands

- Run unit tests: `go test -v ./...`
- Build the binary: `go build -o gsutil ./cmd/gsutil`
- Clean up: `rm gsutil`
