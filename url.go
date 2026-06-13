package gsutil

import (
	"context"
	"os"
	"path"
	"path/filepath"
	"strings"
)

// URL represents a path which can be either a GCS URL or a local path.
type URL struct {
	Raw              string
	IsGCS            bool
	Bucket           string
	Path             string
	HasTrailingSlash bool
}

// ParseURL parses a raw string path into a URL struct.
func ParseURL(raw string) *URL {
	hasTrailingSlash := strings.HasSuffix(raw, "/") || strings.HasSuffix(raw, "\\")
	if strings.HasPrefix(raw, "gs://") {
		trimmed := strings.TrimPrefix(raw, "gs://")
		parts := strings.SplitN(trimmed, "/", 2)
		bucket := parts[0]
		object := ""
		if len(parts) > 1 {
			object = parts[1]
		}
		cleaned := path.Clean(object)
		if cleaned == "." || cleaned == "/" {
			cleaned = ""
		}
		return &URL{
			Raw:              raw,
			IsGCS:            true,
			Bucket:           bucket,
			Path:             cleaned,
			HasTrailingSlash: hasTrailingSlash,
		}
	}
	cleaned := filepath.Clean(raw)
	if cleaned == "." || cleaned == "/" {
		cleaned = raw
	}
	return &URL{
		Raw:              raw,
		IsGCS:            false,
		Path:             cleaned,
		HasTrailingSlash: hasTrailingSlash,
	}
}

// IsDirectory checks if the URL refers to a directory (either local or GCS prefix).
func (u *URL) IsDirectory(ctx context.Context, client StorageClient) (bool, error) {
	if u.IsGCS {
		if u.Path == "" {
			return true, nil
		}
		if u.HasTrailingSlash {
			return true, nil
		}
		// Query prefix with delimiter "/" to see if there are any objects inside
		objects, err := client.ListObjects(ctx, u.Bucket, u.Path+"/", "/")
		if err != nil {
			return false, err
		}
		if len(objects) > 0 {
			return true, nil
		}
		return false, nil
	}

	info, err := os.Stat(u.Path)
	if err != nil {
		if os.IsNotExist(err) {
			if u.HasTrailingSlash {
				return true, nil
			}
			return false, nil
		}
		return false, err
	}
	return info.IsDir(), nil
}

// Join appends sub-elements to the URL's path.
func (u *URL) Join(elem ...string) *URL {
	var newPath string
	if u.IsGCS {
		newPath = path.Join(append([]string{u.Path}, elem...)...)
	} else {
		newPath = filepath.Join(append([]string{u.Path}, elem...)...)
	}
	return &URL{
		Raw:              u.Raw,
		IsGCS:            u.IsGCS,
		Bucket:           u.Bucket,
		Path:             newPath,
		HasTrailingSlash: false,
	}
}

// Base returns the final component of the path.
func (u *URL) Base() string {
	if u.IsGCS {
		return path.Base(u.Path)
	}
	return filepath.Base(u.Path)
}
