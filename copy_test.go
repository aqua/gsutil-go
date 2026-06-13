package gsutil

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type mockClient struct {
	store map[string]map[string][]byte
}

func newMockClient() *mockClient {
	return &mockClient{
		store: make(map[string]map[string][]byte),
	}
}

type mockWriter struct {
	client *mockClient
	bucket string
	object string
	buf    *bytes.Buffer
}

func (mw *mockWriter) Write(p []byte) (int, error) {
	return mw.buf.Write(p)
}

func (mw *mockWriter) Close() error {
	if mw.client.store[mw.bucket] == nil {
		mw.client.store[mw.bucket] = make(map[string][]byte)
	}
	mw.client.store[mw.bucket][mw.object] = mw.buf.Bytes()
	return nil
}

type mockReader struct {
	*bytes.Reader
}

func (mr *mockReader) Close() error {
	return nil
}

func (c *mockClient) ListObjects(ctx context.Context, bucket, prefix, delimiter string) ([]*ObjectAttrs, error) {
	b, ok := c.store[bucket]
	if !ok {
		return nil, nil
	}
	var results []*ObjectAttrs
	seenPrefixes := make(map[string]bool)
	for objName := range b {
		if !strings.HasPrefix(objName, prefix) {
			continue
		}
		if delimiter == "/" {
			rel := strings.TrimPrefix(objName, prefix)
			slashIdx := strings.Index(rel, "/")
			if slashIdx != -1 {
				dirPrefix := prefix + rel[:slashIdx+1]
				if !seenPrefixes[dirPrefix] {
					seenPrefixes[dirPrefix] = true
					results = append(results, &ObjectAttrs{Name: dirPrefix, Size: 0})
				}
			} else {
				results = append(results, &ObjectAttrs{
					Name:           objName,
					Size:           int64(len(b[objName])),
					Created:        time.Date(2026, 6, 13, 18, 53, 53, 0, time.UTC),
					Updated:        time.Date(2026, 6, 13, 18, 53, 53, 0, time.UTC),
					StorageClass:   "STANDARD",
					ContentType:    "text/plain",
					CRC32C:         12345,
					MD5:            []byte("md5hash"),
					Etag:           "mock-etag",
					Generation:     123456789,
					Metageneration: 1,
					ACL:            []ACLRule{{Entity: "user-test", Role: "OWNER"}},
				})
			}
		} else {
			results = append(results, &ObjectAttrs{
				Name:           objName,
				Size:           int64(len(b[objName])),
				Created:        time.Date(2026, 6, 13, 18, 53, 53, 0, time.UTC),
				Updated:        time.Date(2026, 6, 13, 18, 53, 53, 0, time.UTC),
				StorageClass:   "STANDARD",
				ContentType:    "text/plain",
				CRC32C:         12345,
				MD5:            []byte("md5hash"),
				Etag:           "mock-etag",
				Generation:     123456789,
				Metageneration: 1,
				ACL:            []ACLRule{{Entity: "user-test", Role: "OWNER"}},
			})
		}
	}
	return results, nil
}

func (c *mockClient) NewReader(ctx context.Context, bucket, object string) (io.ReadCloser, *ObjectAttrs, error) {
	b, ok := c.store[bucket]
	if !ok {
		return nil, nil, fmt.Errorf("bucket not found")
	}
	content, ok := b[object]
	if !ok {
		return nil, nil, fmt.Errorf("object not found")
	}
	return &mockReader{bytes.NewReader(content)}, &ObjectAttrs{
		Name:           object,
		Size:           int64(len(content)),
		Created:        time.Date(2026, 6, 13, 18, 53, 53, 0, time.UTC),
		Updated:        time.Date(2026, 6, 13, 18, 53, 53, 0, time.UTC),
		StorageClass:   "STANDARD",
		ContentType:    "text/plain",
		CRC32C:         12345,
		MD5:            []byte("md5hash"),
		Etag:           "mock-etag",
		Generation:     123456789,
		Metageneration: 1,
		ACL:            []ACLRule{{Entity: "user-test", Role: "OWNER"}},
	}, nil
}

func (c *mockClient) NewWriter(ctx context.Context, bucket, object string) (io.WriteCloser, error) {
	return &mockWriter{
		client: c,
		bucket: bucket,
		object: object,
		buf:    new(bytes.Buffer),
	}, nil
}

func (c *mockClient) ObjectExists(ctx context.Context, bucket, object string) (bool, error) {
	b, ok := c.store[bucket]
	if !ok {
		return false, nil
	}
	_, ok = b[object]
	return ok, nil
}

func (c *mockClient) CopyObject(ctx context.Context, srcBucket, srcObject, dstBucket, dstObject string) error {
	b, ok := c.store[srcBucket]
	if !ok {
		return fmt.Errorf("source bucket not found")
	}
	content, ok := b[srcObject]
	if !ok {
		return fmt.Errorf("source object not found")
	}
	if c.store[dstBucket] == nil {
		c.store[dstBucket] = make(map[string][]byte)
	}
	c.store[dstBucket][dstObject] = content
	return nil
}

func (c *mockClient) ListBuckets(ctx context.Context, projectID string) ([]string, error) {
	var buckets []string
	for b := range c.store {
		buckets = append(buckets, b)
	}
	return buckets, nil
}

func (c *mockClient) BucketAttrs(ctx context.Context, bucket string) (*BucketAttrs, error) {
	_, ok := c.store[bucket]
	if !ok {
		return nil, fmt.Errorf("bucket not found")
	}
	return &BucketAttrs{
		Name:         bucket,
		StorageClass: "STANDARD",
		Location:     "US",
		Created:      time.Unix(0, 0),
	}, nil
}

func TestCopyLocalToGCS(t *testing.T) {
	tmpDir := t.TempDir()
	file1Path := filepath.Join(tmpDir, "file1.txt")
	if err := os.WriteFile(file1Path, []byte("hello world"), 0644); err != nil {
		t.Fatal(err)
	}

	client := newMockClient()
	client.store["my-bucket"] = make(map[string][]byte)

	// Copy single file
	err := Copy(context.Background(), client, []string{file1Path}, "gs://my-bucket/destination.txt", false, false, false)
	if err != nil {
		t.Fatal(err)
	}

	content, exists := client.store["my-bucket"]["destination.txt"]
	if !exists {
		t.Fatal("destination.txt does not exist in mock store")
	}
	if string(content) != "hello world" {
		t.Errorf("expected 'hello world', got '%s'", string(content))
	}
}

func TestCopyLocalToGCSNoClobber(t *testing.T) {
	tmpDir := t.TempDir()
	file1Path := filepath.Join(tmpDir, "file1.txt")
	if err := os.WriteFile(file1Path, []byte("new content"), 0644); err != nil {
		t.Fatal(err)
	}

	client := newMockClient()
	client.store["my-bucket"] = map[string][]byte{
		"destination.txt": []byte("old content"),
	}

	// Copy single file with no-clobber
	err := Copy(context.Background(), client, []string{file1Path}, "gs://my-bucket/destination.txt", false, false, true)
	if err != nil {
		t.Fatal(err)
	}

	content := client.store["my-bucket"]["destination.txt"]
	if string(content) != "old content" {
		t.Errorf("expected 'old content' to be preserved, but got '%s'", string(content))
	}
}

func TestCopyRecursive(t *testing.T) {
	tmpDir := t.TempDir()
	srcDir := filepath.Join(tmpDir, "src")
	if err := os.MkdirAll(filepath.Join(srcDir, "sub"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(srcDir, "a.txt"), []byte("file a"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(srcDir, "sub/b.txt"), []byte("file b"), 0644); err != nil {
		t.Fatal(err)
	}

	client := newMockClient()
	client.store["my-bucket"] = make(map[string][]byte)

	// Copy recursively when destination subdirectory does not exist
	err := Copy(context.Background(), client, []string{srcDir}, "gs://my-bucket/dest-dir", true, false, false)
	if err != nil {
		t.Fatal(err)
	}

	// Because dest-dir does not exist as a directory, the files are copied as dest-dir/a.txt and dest-dir/sub/b.txt
	if string(client.store["my-bucket"]["dest-dir/a.txt"]) != "file a" {
		t.Errorf("expected 'file a', got '%s'", string(client.store["my-bucket"]["dest-dir/a.txt"]))
	}
	if string(client.store["my-bucket"]["dest-dir/sub/b.txt"]) != "file b" {
		t.Errorf("expected 'file b', got '%s'", string(client.store["my-bucket"]["dest-dir/sub/b.txt"]))
	}

	// Now destination subdirectory exists because we have objects with prefix "dest-dir/"
	// Copy recursively again: should copy the last component "src" inside "dest-dir"
	err = Copy(context.Background(), client, []string{srcDir}, "gs://my-bucket/dest-dir", true, false, false)
	if err != nil {
		t.Fatal(err)
	}

	if string(client.store["my-bucket"]["dest-dir/src/a.txt"]) != "file a" {
		t.Errorf("expected 'file a', got '%s'", string(client.store["my-bucket"]["dest-dir/src/a.txt"]))
	}
}

func TestCopyGCSToLocalRecursive(t *testing.T) {
	client := newMockClient()
	client.store["my-bucket"] = map[string][]byte{
		"data/a.txt":     []byte("file a"),
		"data/sub/b.txt": []byte("file b"),
	}

	tmpDir := t.TempDir()
	destDir := filepath.Join(tmpDir, "download")

	// destDir does not exist yet. So files are downloaded directly under download/
	err := Copy(context.Background(), client, []string{"gs://my-bucket/data"}, destDir, true, false, false)
	if err != nil {
		t.Fatal(err)
	}

	aBytes, err := os.ReadFile(filepath.Join(destDir, "a.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if string(aBytes) != "file a" {
		t.Errorf("expected 'file a', got '%s'", string(aBytes))
	}

	bBytes, err := os.ReadFile(filepath.Join(destDir, "sub/b.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if string(bBytes) != "file b" {
		t.Errorf("expected 'file b', got '%s'", string(bBytes))
	}
}

func TestCopyExcludeSymlinks(t *testing.T) {
	tmpDir := t.TempDir()
	file1Path := filepath.Join(tmpDir, "file1.txt")
	if err := os.WriteFile(file1Path, []byte("real content"), 0644); err != nil {
		t.Fatal(err)
	}

	symlinkPath := filepath.Join(tmpDir, "link.txt")
	if err := os.Symlink(file1Path, symlinkPath); err != nil {
		t.Skip("symlink creation failed (might lack privileges on Windows, skipping test)")
	}

	client := newMockClient()
	client.store["my-bucket"] = make(map[string][]byte)

	// Copy with -e (exclude symlinks)
	err := Copy(context.Background(), client, []string{symlinkPath}, "gs://my-bucket/link.txt", false, true, false)
	if err != nil {
		t.Fatal(err)
	}

	if _, exists := client.store["my-bucket"]["link.txt"]; exists {
		t.Error("link.txt was copied despite -e flag")
	}

	// Copy without -e (follow symlink)
	err = Copy(context.Background(), client, []string{symlinkPath}, "gs://my-bucket/link.txt", false, false, false)
	if err != nil {
		t.Fatal(err)
	}

	if string(client.store["my-bucket"]["link.txt"]) != "real content" {
		t.Errorf("expected 'real content', got '%s'", string(client.store["my-bucket"]["link.txt"]))
	}
}
