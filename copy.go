package gsutil

import (
	"context"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"
)

// Copy executes the copy operation according to the provided options.
func Copy(ctx context.Context, client StorageClient, srcStrings []string, dstString string, recursive, excludeSymlinks, noClobber bool) error {
	sources, err := resolveSources(ctx, client, srcStrings)
	if err != nil {
		return err
	}

	dst := ParseURL(dstString)
	dstIsDir, err := dst.IsDirectory(ctx, client)
	if err != nil {
		return err
	}

	if len(sources) > 1 && !dstIsDir {
		return fmt.Errorf("destination URL must name a directory, bucket, or bucket subdirectory for multi-source copy")
	}

	for _, src := range sources {
		srcIsDir, err := src.IsDirectory(ctx, client)
		if err != nil {
			return err
		}

		if srcIsDir {
			if !recursive {
				fmt.Fprintf(os.Stderr, "Skipping directory %s\n", src.Raw)
				continue
			}

			// Destination must not exist as a file if copying a directory
			if !dstIsDir {
				var dstExists bool
				if dst.IsGCS {
					dstExists, err = client.ObjectExists(ctx, dst.Bucket, dst.Path)
				} else {
					_, err = os.Stat(dst.Path)
					dstExists = err == nil
				}
				if dstExists {
					return fmt.Errorf("cannot copy directory to a file: %s", dst.Raw)
				}
			}

			// Find all nested files in the source directory
			type fileItem struct {
				SrcPath string
				RelPath string
			}
			var filesToCopy []fileItem

			if src.IsGCS {
				objects, err := client.ListObjects(ctx, src.Bucket, src.Path+"/", "")
				if err != nil {
					return err
				}
				for _, obj := range objects {
					if strings.HasSuffix(obj.Name, "/") {
						continue // skip placeholder
					}
					rel := strings.TrimPrefix(obj.Name, src.Path+"/")
					filesToCopy = append(filesToCopy, fileItem{SrcPath: obj.Name, RelPath: rel})
				}
			} else {
				err = filepath.WalkDir(src.Path, func(path string, d os.DirEntry, err error) error {
					if err != nil {
						return err
					}
					if d.IsDir() {
						return nil
					}
					if d.Type()&os.ModeSymlink != 0 {
						if excludeSymlinks {
							return nil
						}
						resolvedInfo, err := os.Stat(path)
						if err != nil {
							return nil // skip broken symlink
						}
						if resolvedInfo.IsDir() {
							return nil // skip symlink to directory
						}
					}
					rel, err := filepath.Rel(src.Path, path)
					if err != nil {
						return err
					}
					filesToCopy = append(filesToCopy, fileItem{SrcPath: path, RelPath: rel})
					return nil
				})
				if err != nil {
					return err
				}
			}

			// Map and copy each file
			srcLastDir := src.Base()
			for _, file := range filesToCopy {
				var fileDst *URL
				if !dstIsDir || srcLastDir == "." || srcLastDir == ".." || srcLastDir == "/" || srcLastDir == "" {
					fileDst = dst.Join(file.RelPath)
				} else {
					fileDst = dst.Join(srcLastDir, file.RelPath)
				}

				var fileSrc *URL
				if src.IsGCS {
					fileSrc = &URL{
						Raw:              "gs://" + src.Bucket + "/" + file.SrcPath,
						IsGCS:            true,
						Bucket:           src.Bucket,
						Path:             file.SrcPath,
						HasTrailingSlash: false,
					}
				} else {
					fileSrc = &URL{
						Raw:              file.SrcPath,
						IsGCS:            false,
						Path:             file.SrcPath,
						HasTrailingSlash: false,
					}
				}

				if err := copyOne(ctx, client, fileSrc, fileDst, excludeSymlinks, noClobber); err != nil {
					return err
				}
			}

		} else {
			// Single file copy
			var fileDst *URL
			if dstIsDir {
				fileDst = dst.Join(src.Base())
			} else {
				fileDst = dst
			}

			if err := copyOne(ctx, client, src, fileDst, excludeSymlinks, noClobber); err != nil {
				return err
			}
		}
	}

	return nil
}

func resolveSources(ctx context.Context, client StorageClient, srcStrings []string) ([]*URL, error) {
	var resolved []*URL
	for _, srcStr := range srcStrings {
		u := ParseURL(srcStr)
		if u.IsGCS {
			if hasWildcard(u.Path) {
				matches, err := expandGCSWildcard(ctx, client, u.Bucket, u.Path)
				if err != nil {
					return nil, err
				}
				if len(matches) == 0 {
					return nil, fmt.Errorf("no matches found for %s", srcStr)
				}
				resolved = append(resolved, matches...)
			} else {
				resolved = append(resolved, u)
			}
		} else {
			if hasWildcard(u.Path) {
				matches, err := expandLocalWildcard(u.Path)
				if err != nil {
					return nil, err
				}
				if len(matches) == 0 {
					return nil, fmt.Errorf("no matches found for %s", srcStr)
				}
				resolved = append(resolved, matches...)
			} else {
				resolved = append(resolved, u)
			}
		}
	}
	return resolved, nil
}

func hasWildcard(p string) bool {
	return strings.ContainsAny(p, "*?[")
}

func splitWildcard(p string) (prefix string, pattern string) {
	idx := strings.IndexAny(p, "*?[")
	if idx == -1 {
		return p, ""
	}
	slashIdx := strings.LastIndex(p[:idx], "/")
	if slashIdx == -1 {
		return "", p
	}
	return p[:slashIdx+1], p
}

func expandGCSWildcard(ctx context.Context, client StorageClient, bucket, pattern string) ([]*URL, error) {
	prefix, pat := splitWildcard(pattern)
	lastSlash := strings.LastIndex(pattern, "/")
	idx := strings.IndexAny(pattern, "*?[")

	useDelimiter := "/"
	if idx < lastSlash {
		useDelimiter = ""
	}

	objects, err := client.ListObjects(ctx, bucket, prefix, useDelimiter)
	if err != nil {
		return nil, err
	}

	var urls []*URL
	for _, obj := range objects {
		nameToMatch := obj.Name
		isDir := strings.HasSuffix(obj.Name, "/")
		if isDir {
			nameToMatch = strings.TrimSuffix(obj.Name, "/")
		}

		matched, err := path.Match(pat, nameToMatch)
		if err == nil && matched {
			urls = append(urls, &URL{
				Raw:              "gs://" + bucket + "/" + obj.Name,
				IsGCS:            true,
				Bucket:           bucket,
				Path:             obj.Name,
				HasTrailingSlash: isDir,
			})
		}
	}
	return urls, nil
}

func expandLocalWildcard(pattern string) ([]*URL, error) {
	matches, err := filepath.Glob(pattern)
	if err != nil {
		return nil, err
	}
	var urls []*URL
	for _, match := range matches {
		info, err := os.Lstat(match)
		if err != nil {
			continue
		}
		isDir := info.IsDir()
		urls = append(urls, &URL{
			Raw:              match,
			IsGCS:            false,
			Path:             filepath.Clean(match),
			HasTrailingSlash: isDir,
		})
	}
	return urls, nil
}

func copyOne(ctx context.Context, client StorageClient, src *URL, dst *URL, excludeSymlinks, noClobber bool) error {
	if !src.IsGCS {
		info, err := os.Lstat(src.Path)
		if err != nil {
			return err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			if excludeSymlinks {
				return nil
			}
		}
	}

	srcRaw := src.Raw
	if !src.IsGCS {
		srcRaw = "file://" + src.Path
	}
	dstRaw := dst.Raw
	if !dst.IsGCS {
		dstRaw = "file://" + dst.Path
	}
	fmt.Printf("Copying %s to %s...\n", srcRaw, dstRaw)

	if src.IsGCS && dst.IsGCS {
		return copyGCSToGCS(ctx, client, src.Bucket, src.Path, dst.Bucket, dst.Path, noClobber)
	} else if src.IsGCS && !dst.IsGCS {
		return copyGCSToLocal(ctx, client, src.Bucket, src.Path, dst.Path, noClobber)
	} else if !src.IsGCS && dst.IsGCS {
		return copyLocalToGCS(ctx, client, src.Path, dst.Bucket, dst.Path, noClobber)
	} else {
		return copyLocalToLocal(src.Path, dst.Path, noClobber)
	}
}

func copyLocalToLocal(srcPath, dstPath string, noClobber bool) error {
	if noClobber {
		if _, err := os.Stat(dstPath); err == nil {
			fmt.Printf("Skipping existing item: file://%s\n", dstPath)
			return nil
		}
	}

	srcFile, err := os.Open(srcPath)
	if err != nil {
		return err
	}
	defer srcFile.Close()

	srcInfo, err := srcFile.Stat()
	if err != nil {
		return err
	}

	if err := os.MkdirAll(filepath.Dir(dstPath), 0755); err != nil {
		return err
	}

	dstFile, err := os.OpenFile(dstPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, srcInfo.Mode().Perm())
	if err != nil {
		return err
	}
	defer dstFile.Close()

	_, err = io.Copy(dstFile, srcFile)
	return err
}

func copyLocalToGCS(ctx context.Context, client StorageClient, srcPath string, dstBucket, dstObject string, noClobber bool) error {
	if noClobber {
		exists, err := client.ObjectExists(ctx, dstBucket, dstObject)
		if err != nil {
			return err
		}
		if exists {
			fmt.Printf("Skipping existing item: gs://%s/%s\n", dstBucket, dstObject)
			return nil
		}
	}

	srcFile, err := os.Open(srcPath)
	if err != nil {
		return err
	}
	defer srcFile.Close()

	gcsWriter, err := client.NewWriter(ctx, dstBucket, dstObject)
	if err != nil {
		return err
	}

	if _, err := io.Copy(gcsWriter, srcFile); err != nil {
		gcsWriter.Close()
		return err
	}

	return gcsWriter.Close()
}

func copyGCSToLocal(ctx context.Context, client StorageClient, srcBucket, srcObject string, dstPath string, noClobber bool) error {
	if strings.HasSuffix(srcObject, "/") {
		return nil
	}

	if noClobber {
		if _, err := os.Stat(dstPath); err == nil {
			fmt.Printf("Skipping existing item: file://%s\n", dstPath)
			return nil
		}
	}

	gcsReader, _, err := client.NewReader(ctx, srcBucket, srcObject)
	if err != nil {
		return err
	}
	defer gcsReader.Close()

	if err := os.MkdirAll(filepath.Dir(dstPath), 0755); err != nil {
		return err
	}

	dstFile, err := os.OpenFile(dstPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0644)
	if err != nil {
		return err
	}
	defer dstFile.Close()

	_, err = io.Copy(dstFile, gcsReader)
	return err
}

func copyGCSToGCS(ctx context.Context, client StorageClient, srcBucket, srcObject string, dstBucket, dstObject string, noClobber bool) error {
	if noClobber {
		exists, err := client.ObjectExists(ctx, dstBucket, dstObject)
		if err != nil {
			return err
		}
		if exists {
			fmt.Printf("Skipping existing item: gs://%s/%s\n", dstBucket, dstObject)
			return nil
		}
	}

	return client.CopyObject(ctx, srcBucket, srcObject, dstBucket, dstObject)
}
