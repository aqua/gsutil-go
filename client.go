package gsutil

import (
	"context"
	"io"

	"cloud.google.com/go/storage"
	"google.golang.org/api/iterator"
	"google.golang.org/api/option"
)

// ObjectAttrs holds metadata about a storage object or directory prefix.
type ObjectAttrs struct {
	Name string
	Size int64
}

// StorageClient defines our interface for interacting with GCS.
type StorageClient interface {
	ListObjects(ctx context.Context, bucket, prefix, delimiter string) ([]*ObjectAttrs, error)
	NewReader(ctx context.Context, bucket, object string) (io.ReadCloser, *ObjectAttrs, error)
	NewWriter(ctx context.Context, bucket, object string) (io.WriteCloser, error)
	ObjectExists(ctx context.Context, bucket, object string) (bool, error)
	CopyObject(ctx context.Context, srcBucket, srcObject, dstBucket, dstObject string) error
}

type realStorageClient struct {
	client *storage.Client
}

// NewRealStorageClient creates a GCS-backed StorageClient.
func NewRealStorageClient(ctx context.Context, opts ...option.ClientOption) (StorageClient, error) {
	client, err := storage.NewClient(ctx, opts...)
	if err != nil {
		return nil, err
	}
	return &realStorageClient{client: client}, nil
}

func (c *realStorageClient) ListObjects(ctx context.Context, bucket, prefix, delimiter string) ([]*ObjectAttrs, error) {
	it := c.client.Bucket(bucket).Objects(ctx, &storage.Query{
		Prefix:    prefix,
		Delimiter: delimiter,
	})
	var results []*ObjectAttrs
	for {
		attrs, err := it.Next()
		if err == iterator.Done {
			break
		}
		if err != nil {
			return nil, err
		}
		if attrs.Prefix != "" {
			results = append(results, &ObjectAttrs{
				Name: attrs.Prefix,
				Size: 0,
			})
		} else {
			results = append(results, &ObjectAttrs{
				Name: attrs.Name,
				Size: attrs.Size,
			})
		}
	}
	return results, nil
}

func (c *realStorageClient) NewReader(ctx context.Context, bucket, object string) (io.ReadCloser, *ObjectAttrs, error) {
	rc, err := c.client.Bucket(bucket).Object(object).NewReader(ctx)
	if err != nil {
		return nil, nil, err
	}
	attrs, err := c.client.Bucket(bucket).Object(object).Attrs(ctx)
	if err != nil {
		rc.Close()
		return nil, nil, err
	}
	return rc, &ObjectAttrs{Name: attrs.Name, Size: attrs.Size}, nil
}

func (c *realStorageClient) NewWriter(ctx context.Context, bucket, object string) (io.WriteCloser, error) {
	return c.client.Bucket(bucket).Object(object).NewWriter(ctx), nil
}

func (c *realStorageClient) ObjectExists(ctx context.Context, bucket, object string) (bool, error) {
	_, err := c.client.Bucket(bucket).Object(object).Attrs(ctx)
	if err == storage.ErrObjectNotExist {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, nil
}

func (c *realStorageClient) CopyObject(ctx context.Context, srcBucket, srcObject, dstBucket, dstObject string) error {
	src := c.client.Bucket(srcBucket).Object(srcObject)
	dst := c.client.Bucket(dstBucket).Object(dstObject)
	_, err := dst.CopierFrom(src).Run(ctx)
	return err
}
