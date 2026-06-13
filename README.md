# gsutil-go

Partial replacement for Google's deprecated gsutil.

gsutil was a standalone python script that could do a range of operations on
Google Cloud Storage. Google replaced it with a subcommand of their gcloud
cli which was functionally similar, but the google-cloud-cli package is
massively more expensive to install and upgrade, making it useless on
low-spec VMs.

This package reimplements the most common 'cp' functionality in a standalone
binary.

## Build and Install

To build the executable:

```bash
go build -o gsutil ./cmd/gsutil
```

## Command Usage: cp

The `cp` subcommand copies data between your local file system and Google Cloud Storage (GCS), within the cloud, or locally.

```bash
./gsutil cp [OPTION]... src_url dst_url
./gsutil cp [OPTION]... src_url... dst_url
```

### Options

- `-e`  
  Exclude symlinks. When specified, symbolic links are not copied.
- `-n`  
  No-clobber. When specified, existing files or objects at the destination are not replaced. Skipped items are reported in the output.
- `-r`, `-R`  
  Recursive copy. Enables directories, buckets, and bucket subdirectories to be copied recursively. Without this flag, directories/subdirectories are skipped.

### Examples

- **Local to GCS Upload**:
  ```bash
  ./gsutil cp file.txt gs://my-bucket/path/file.txt
  ```

- **GCS to Local Download**:
  ```bash
  ./gsutil cp gs://my-bucket/path/file.txt ./file.txt
  ```

- **Recursive Upload**:
  ```bash
  ./gsutil cp -r my-directory gs://my-bucket/backup/
  ```

- **Recursive Download**:
  ```bash
  ./gsutil cp -r gs://my-bucket/backup/ ./restored-backup
  ```

- **Wildcard Expansion**:
  ```bash
  ./gsutil cp gs://my-bucket/*.txt .
  ```

## Key Features

1. **Lazy Credentials**: The GCS storage client is only initialized if a `gs://` URL is present in the source or destination parameters. This enables local-to-local file transfers to run without requiring Google Cloud Storage authentication.
2. **Wildcard & Globbing Support**: Supports glob matching (`*`, `?`, `[char-class]`) for GCS paths recursively and non-recursively.
