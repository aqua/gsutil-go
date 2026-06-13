package main

import (
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/aqua/gsutil-go"
)

func main() {
	if len(os.Args) < 2 {
		printUsage()
		os.Exit(1)
	}

	subcommand := os.Args[1]
	if subcommand != "cp" {
		fmt.Fprintf(os.Stderr, "Unknown command: %s\n", subcommand)
		printUsage()
		os.Exit(1)
	}

	var recursive bool
	var excludeSymlinks bool
	var noClobber bool
	var args []string

	// Parse flags manually for "cp" subcommand to support combined flags (e.g. -rn)
	for i := 2; i < len(os.Args); i++ {
		arg := os.Args[i]
		if strings.HasPrefix(arg, "-") && arg != "-" {
			flagStr := strings.TrimPrefix(arg, "-")
			for _, ch := range flagStr {
				switch ch {
				case 'r', 'R':
					recursive = true
				case 'e':
					excludeSymlinks = true
				case 'n':
					noClobber = true
				default:
					fmt.Fprintf(os.Stderr, "Command-line prefix exception: unknown flag: -%c\n", ch)
					os.Exit(1)
				}
			}
		} else {
			args = append(args, arg)
		}
	}

	if len(args) < 2 {
		fmt.Fprintf(os.Stderr, "Command-line prefix exception: gsutil cp requires at least a source and a destination.\n")
		os.Exit(1)
	}

	sources := args[:len(args)-1]
	destination := args[len(args)-1]

	ctx := context.Background()

	// Determine if GCS client is needed
	gcsNeeded := false
	if strings.HasPrefix(destination, "gs://") {
		gcsNeeded = true
	}
	for _, src := range sources {
		if strings.HasPrefix(src, "gs://") {
			gcsNeeded = true
		}
	}

	var client gsutil.StorageClient
	if gcsNeeded {
		var err error
		client, err = gsutil.NewRealStorageClient(ctx)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Failed to initialize GCS client: %v\n", err)
			os.Exit(1)
		}
	}

	err := gsutil.Copy(ctx, client, sources, destination, recursive, excludeSymlinks, noClobber)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
}

func printUsage() {
	fmt.Fprintf(os.Stderr, `Usage:
  gsutil cp [OPTION]... src_url dst_url
  gsutil cp [OPTION]... src_url... dst_url

Options:
  -e             Exclude symlinks. When specified, symbolic links are not copied.
  -n             No-clobber. When specified, existing files or objects at the
                 destination are not replaced. Any items that are skipped
                 by this option are reported as skipped.
  -r, -R         Synonymous. Enable directories, buckets, and bucket subdirectories
                 to be copied recursively.
`)
}
