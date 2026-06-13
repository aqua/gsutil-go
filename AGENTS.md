# developer information for gsutil-go

This project implements a Go-based partial replacement for `gsutil cp`.

## Code Layout

- **`client.go`**: Defines the `StorageClient` interface and wraps the official `cloud.google.com/go/storage` library. This abstraction permits GCS actions to be mocked during unit tests. Extended to support object/bucket metadata retrieval and bucket listing.
- **`url.go`**: Defines the `URL` struct, representing both local filesystems and GCS. Includes helpers for detecting directories/prefixes (`IsDirectory`) and handling paths.
- **`copy.go`**: The core execution engine for copying files/objects. Handles wildcard globbing, mapping source hierarchies to destination names (following Linux `cp` rules), and file transfer orchestration.
- **`ls.go`**: The core execution engine for listing files/objects/buckets. Implements flat listing, recursive groupings, detailed formatting (`-l`), full attributes (`-L`), and matching directory printing (`-d`).
- **`copy_test.go`**: Unit tests utilizing an in-memory `mockClient` implementation.
- **`ls_test.go`**: Unit tests for the `ls` subcommand.
- **`cmd/gsutil/main.go`**: Entrypoint, parses CLI options for `cp` and `ls` subcommands.

## Key Design Principles

1. **Lazy GCS Client Initialization (for cp)**: The GCS client is only instantiated when a GCS URL (`gs://`) is present in the source or destination inputs. This enables credential-free local-to-local copy operations.
2. **Wildcard Expansion**:
   - GCS: `expandGCSWildcard` handles glob characters (`*`, `?`, `[`). Non-recursive searches (wildcards only in the final segment) list with delimiter `/` for performance. Recursive directory wildcards list without a delimiter.
   - Local: standard `filepath.Glob` is used.
3. **Naming Logic**: Consistent with Linux `cp`. If the destination is an existing directory, sources are copied inside it (using their base component). If the destination does not exist, the source contents are mapped directly.
4. **Interactive Mocking**: The in-memory `mockClient` dynamically generates GCS metadata fields (CRC32C, MD5, dates) for consistent, predictable test output checks.

## Development Commands

- Run unit tests: `go test -v ./...`
- Build the binary: `go build -o gsutil ./cmd/gsutil`
- Clean up: `rm gsutil`
