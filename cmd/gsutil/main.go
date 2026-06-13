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
	switch subcommand {
	case "cp":
		runCp()
	case "ls":
		runLs()
	default:
		fmt.Fprintf(os.Stderr, "Unknown command: %s\n", subcommand)
		printUsage()
		os.Exit(1)
	}
}

func runCp() {
	var recursive bool
	var excludeSymlinks bool
	var noClobber bool
	var args []string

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

func runLs() {
	var recursive bool
	var listLong bool
	var listDetails bool
	var listSubdirName bool
	var listBucketInfo bool
	var projectID string
	var args []string

	for i := 2; i < len(os.Args); i++ {
		arg := os.Args[i]
		if strings.HasPrefix(arg, "-") && arg != "-" {
			if arg == "-p" {
				if i+1 >= len(os.Args) {
					fmt.Fprintf(os.Stderr, "Command-line prefix exception: -p option requires a value\n")
					os.Exit(1)
				}
				projectID = os.Args[i+1]
				i++
				continue
			}
			flagStr := strings.TrimPrefix(arg, "-")
			for _, ch := range flagStr {
				switch ch {
				case 'r', 'R':
					recursive = true
				case 'l':
					listLong = true
				case 'L':
					listDetails = true
				case 'd':
					listSubdirName = true
				case 'b':
					listBucketInfo = true
				case 'a':
					// accepted but no-op
				default:
					fmt.Fprintf(os.Stderr, "Command-line prefix exception: unknown flag: -%c\n", ch)
					os.Exit(1)
				}
			}
		} else {
			args = append(args, arg)
		}
	}

	ctx := context.Background()
	client, err := gsutil.NewRealStorageClient(ctx)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to initialize GCS client: %v\n", err)
		os.Exit(1)
	}

	err = gsutil.Ls(ctx, client, args, recursive, listLong, listDetails, listSubdirName, listBucketInfo, projectID)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
}

func printUsage() {
	fmt.Fprintf(os.Stderr, `Usage:
  gsutil [COMMAND] [OPTION]...

Commands:
  cp             Copy files and objects.
  ls             List providers, buckets, or objects.

Use "gsutil [COMMAND] --help" or refer to the help files for details on options.
`)
}
