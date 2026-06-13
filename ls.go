package gsutil

import (
	"context"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"os"
	"path"
	"strings"
)

// Ls executes the ls operation according to the provided options.
func Ls(ctx context.Context, client StorageClient, urls []string, recursive, listLong, listDetails, listSubdirName, listBucketInfo bool, projectID string) error {
	// 1. Resolve project ID if needed
	if projectID == "" {
		projectID = os.Getenv("GOOGLE_CLOUD_PROJECT")
		if projectID == "" {
			projectID = os.Getenv("GCLOUD_PROJECT")
		}
	}

	var targets []*URL

	// 2. If no URLs specified, list all buckets in the project
	if len(urls) == 0 {
		if projectID == "" {
			return fmt.Errorf("project ID must be specified (use -p or set GOOGLE_CLOUD_PROJECT)")
		}
		buckets, err := client.ListBuckets(ctx, projectID)
		if err != nil {
			return err
		}
		for _, b := range buckets {
			targets = append(targets, ParseURL("gs://"+b))
		}
	} else {
		// 3. Resolve each URL
		for _, urlStr := range urls {
			if urlStr == "gs://" || urlStr == "gs://*" {
				if projectID == "" {
					return fmt.Errorf("project ID must be specified (use -p or set GOOGLE_CLOUD_PROJECT)")
				}
				buckets, err := client.ListBuckets(ctx, projectID)
				if err != nil {
					return err
				}
				for _, b := range buckets {
					targets = append(targets, ParseURL("gs://"+b))
				}
				continue
			}

			u := ParseURL(urlStr)
			if !u.IsGCS {
				return fmt.Errorf("ls subcommand only supports GCS (gs://) URLs")
			}

			// Check if bucket has wildcards
			if hasWildcard(u.Bucket) {
				if projectID == "" {
					return fmt.Errorf("project ID must be specified (use -p or set GOOGLE_CLOUD_PROJECT)")
				}
				buckets, err := client.ListBuckets(ctx, projectID)
				if err != nil {
					return err
				}
				for _, b := range buckets {
					matched, err := path.Match(u.Bucket, b)
					if err == nil && matched {
						targets = append(targets, ParseURL("gs://"+b+"/"+u.Path))
					}
				}
				continue
			}

			// Check if object path has wildcards
			if hasWildcard(u.Path) {
				matches, err := expandGCSWildcardForLs(ctx, client, u.Bucket, u.Path)
				if err != nil {
					return err
				}
				if len(matches) == 0 {
					return fmt.Errorf("One or more URLs matched no objects.")
				}
				for _, m := range matches {
					targets = append(targets, &URL{
						Raw:              "gs://" + u.Bucket + "/" + m.Name,
						IsGCS:            true,
						Bucket:           u.Bucket,
						Path:             m.Name,
						HasTrailingSlash: strings.HasSuffix(m.Name, "/"),
					})
				}
				continue
			}

			targets = append(targets, u)
		}
	}

	if len(targets) == 0 {
		return fmt.Errorf("One or more URLs matched no objects.")
	}

	var totalObjects int64
	var totalBytes int64
	var firstSection = true

	// Helper to print a single object
	printObject := func(bucket string, obj *ObjectAttrs) {
		urlStr := "gs://" + bucket + "/" + obj.Name
		totalObjects++
		totalBytes += obj.Size

		if listDetails {
			fmt.Printf("%s:\n", urlStr)
			fmt.Printf("        %-33s%s\n", "Creation time:", obj.Created.UTC().Format("Mon, 02 Jan 2006 15:04:05 GMT"))
			fmt.Printf("        %-33s%s\n", "Update time:", obj.Updated.UTC().Format("Mon, 02 Jan 2006 15:04:05 GMT"))
			fmt.Printf("        %-33s%s\n", "Storage class:", obj.StorageClass)
			fmt.Printf("        %-33s%d\n", "Content-Length:", obj.Size)
			fmt.Printf("        %-33s%s\n", "Content-Type:", obj.ContentType)
			fmt.Printf("        %-33s%s\n", "Hash (crc32c):", encodeCRC32C(obj.CRC32C))
			if len(obj.MD5) > 0 {
				fmt.Printf("        %-33s%s\n", "Hash (md5):", base64.StdEncoding.EncodeToString(obj.MD5))
			}
			fmt.Printf("        %-33s%s\n", "ETag:", obj.Etag)
			fmt.Printf("        %-33s%d\n", "Generation:", obj.Generation)
			fmt.Printf("        %-33s%d\n", "Metageneration:", obj.Metageneration)
			fmt.Printf("        %-33s%s\n", "ACL:", formatACL(obj.ACL))
		} else if listLong {
			sizeStr := fmt.Sprintf("%10d", obj.Size)
			timeStr := obj.Created.UTC().Format("2006-01-02T15:04:05Z")
			fmt.Printf("%s  %s  %s\n", sizeStr, timeStr, urlStr)
		} else {
			fmt.Println(urlStr)
		}
	}

	// Helper to print bucket details
	printBucketDetails := func(bucket string) error {
		attrs, err := client.BucketAttrs(ctx, bucket)
		if err != nil {
			return err
		}
		if listDetails {
			fmt.Printf("gs://%s/ :\n", bucket)
			fmt.Printf("        %-33s%s\n", "Storage class:", attrs.StorageClass)
			fmt.Printf("        %-33s%s\n", "Location constraint:", attrs.Location)
			fmt.Printf("        %-33s%s\n", "Versioning enabled:", formatBool(attrs.VersioningEnabled))
			fmt.Printf("        %-33s%s\n", "Logging configuration:", "None")
			fmt.Printf("        %-33s%s\n", "Website configuration:", "None")
			fmt.Printf("        %-33s%s\n", "CORS configuration:", "None")
			fmt.Printf("        %-33s%s\n", "Lifecycle configuration:", "None")
			fmt.Printf("        %-33s%s\n", "Requester Pays enabled:", formatBool(attrs.RequesterPays))
			fmt.Printf("        %-33s%s\n", "Labels:", "None")
			fmt.Printf("        %-33s%s\n", "Default KMS key:", "None")
			fmt.Printf("        %-33s%s\n", "Time created:", attrs.Created.UTC().Format("Mon, 02 Jan 2006 15:04:05 GMT"))
			fmt.Printf("        %-33s%s\n", "Time updated:", attrs.Created.UTC().Format("Mon, 02 Jan 2006 15:04:05 GMT"))
			fmt.Printf("        %-33s%d\n", "Metageneration:", attrs.MetaGeneration)
			fmt.Printf("        %-33s%s\n", "Bucket Policy Only enabled:", "False")
			fmt.Printf("        %-33s%s\n", "ACL:", formatACL(attrs.ACL))
			fmt.Printf("        %-33s%s\n", "Default ACL:", formatACL(attrs.DefaultObjectACL))
		} else {
			fmt.Printf("gs://%s/\n", bucket)
		}
		return nil
	}

	// 4. Process each target
	for _, target := range targets {
		// Determine if target is a directory
		var isDir bool
		if target.Path == "" {
			isDir = true
		} else if target.HasTrailingSlash {
			isDir = true
		} else {
			// Query GCS to see if there are objects under prefix
			objects, err := client.ListObjects(ctx, target.Bucket, target.Path+"/", "/")
			if err != nil {
				return err
			}
			if len(objects) > 0 {
				isDir = true
			}
		}

		if isDir {
			// Bucket or Subdirectory target
			if listBucketInfo && target.Path == "" {
				if err := printBucketDetails(target.Bucket); err != nil {
					return err
				}
				continue
			}

			if listSubdirName {
				dirURL := "gs://" + target.Bucket + "/"
				if target.Path != "" {
					dirURL += target.Path + "/"
				}
				fmt.Println(dirURL)
				continue
			}

			// List contents
			if recursive {
				// Recursive listing: list all objects recursively
				prefix := target.Path
				if prefix != "" && !strings.HasSuffix(prefix, "/") {
					prefix += "/"
				}
				objects, err := client.ListObjects(ctx, target.Bucket, prefix, "")
				if err != nil {
					return err
				}

				// Group objects by directory prefix
				grouped := make(map[string][]*ObjectAttrs)
				var prefixes []string

				// Ensure the root prefix is always represented
				rootKey := prefix
				if rootKey == "" {
					rootKey = "/"
				}
				grouped[rootKey] = nil

				for _, obj := range objects {
					if strings.HasSuffix(obj.Name, "/") {
						continue // skip placeholder
					}
					// Find parent prefix
					parent := ""
					lastSlash := strings.LastIndex(obj.Name, "/")
					if lastSlash != -1 {
						parent = obj.Name[:lastSlash+1]
					}
					if parent == "" {
						parent = "/"
					}

					if _, ok := grouped[parent]; !ok {
						grouped[parent] = nil
						prefixes = append(prefixes, parent)
					}
					grouped[parent] = append(grouped[parent], obj)
				}

				// Sort prefixes
				// Note: rootKey prefix goes first
				var sortedPrefixes []string
				if _, ok := grouped[rootKey]; ok {
					sortedPrefixes = append(sortedPrefixes, rootKey)
				}
				// Append and sort other prefixes
				var others []string
				for p := range grouped {
					if p != rootKey {
						others = append(others, p)
					}
				}
				// Simple lexicographical sort
				for i := 0; i < len(others); i++ {
					for j := i + 1; j < len(others); j++ {
						if others[i] > others[j] {
							others[i], others[j] = others[j], others[i]
						}
					}
				}
				sortedPrefixes = append(sortedPrefixes, others...)

				for _, p := range sortedPrefixes {
					dirURL := "gs://" + target.Bucket
					if p != "/" {
						dirURL += "/" + p
					} else {
						dirURL += "/"
					}

					if !firstSection {
						fmt.Println()
					}
					firstSection = false

					fmt.Printf("%s:\n", dirURL)
					for _, obj := range grouped[p] {
						printObject(target.Bucket, obj)
					}
				}

			} else {
				// Non-recursive listing: list with delimiter "/"
				prefix := target.Path
				if prefix != "" && !strings.HasSuffix(prefix, "/") {
					prefix += "/"
				}
				objects, err := client.ListObjects(ctx, target.Bucket, prefix, "/")
				if err != nil {
					return err
				}

				// Sort items lexicographically
				for i := 0; i < len(objects); i++ {
					for j := i + 1; j < len(objects); j++ {
						if objects[i].Name > objects[j].Name {
							objects[i], objects[j] = objects[j], objects[i]
						}
					}
				}

				// If printing headers (multiple targets)
				if len(targets) > 1 {
					dirURL := "gs://" + target.Bucket + "/"
					if target.Path != "" {
						dirURL += target.Path + "/"
					}
					if !firstSection {
						fmt.Println()
					}
					fmt.Printf("%s:\n", dirURL)
				}
				firstSection = false

				for _, obj := range objects {
					isSubDir := strings.HasSuffix(obj.Name, "/")
					if isSubDir {
						fmt.Printf("gs://%s/%s\n", target.Bucket, obj.Name)
					} else {
						printObject(target.Bucket, obj)
					}
				}
			}

		} else {
			// Single object target
			// Retrieve full metadata if details required, since expand/Parse might not have had it
			var obj *ObjectAttrs
			if listDetails {
				// We can read object attributes (simulated by reader or ListObjects details)
				// Actually, we can list with prefix target.Path to get its attributes in one go
				matches, err := client.ListObjects(ctx, target.Bucket, target.Path, "")
				if err != nil {
					return err
				}
				for _, m := range matches {
					if m.Name == target.Path {
						obj = m
						break
					}
				}
			}

			if obj == nil {
				// Fallback to basic attributes
				obj = &ObjectAttrs{
					Name: target.Path,
				}
			}

			printObject(target.Bucket, obj)
		}
	}

	// 5. Print totals if requested
	if listLong || listDetails {
		readable := humanReadableBytes(totalBytes)
		fmt.Printf("TOTAL: %d objects, %d bytes (%s)\n", totalObjects, totalBytes, readable)
	}

	return nil
}

func expandGCSWildcardForLs(ctx context.Context, client StorageClient, bucket, pattern string) ([]*ObjectAttrs, error) {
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

	var results []*ObjectAttrs
	for _, obj := range objects {
		nameToMatch := obj.Name
		isDir := strings.HasSuffix(obj.Name, "/")
		if isDir {
			nameToMatch = strings.TrimSuffix(obj.Name, "/")
		}

		matched, err := path.Match(pat, nameToMatch)
		if err == nil && matched {
			results = append(results, obj)
		}
	}
	return results, nil
}

func encodeCRC32C(crc uint32) string {
	b := make([]byte, 4)
	binary.BigEndian.PutUint32(b, crc)
	return base64.StdEncoding.EncodeToString(b)
}

func formatBool(b bool) string {
	if b {
		return "True"
	}
	return "False"
}

func formatACL(rules []ACLRule) string {
	if len(rules) == 0 {
		return "[]"
	}
	b, err := json.MarshalIndent(rules, "    ", "  ")
	if err != nil {
		return "[]"
	}
	lines := strings.Split(string(b), "\n")
	for i, line := range lines {
		if i > 0 {
			lines[i] = "    " + line
		}
	}
	return strings.Join(lines, "\n")
}

func humanReadableBytes(b int64) string {
	const unit = 1024
	if b < unit {
		return fmt.Sprintf("%d B", b)
	}
	div, exp := int64(unit), 0
	for n := b / unit; n >= unit; n /= unit {
		div *= unit
		exp++
	}
	value := float64(b) / float64(div)
	units := []string{"KiB", "MiB", "GiB", "TiB", "PiB"}
	s := fmt.Sprintf("%.2f", value)
	s = strings.TrimSuffix(s, "0")
	s = strings.TrimSuffix(s, "0")
	s = strings.TrimSuffix(s, ".")
	return fmt.Sprintf("%s %s", s, units[exp])
}
