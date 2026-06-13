package gsutil

import (
	"context"
	"io"
	"time"

	"cloud.google.com/go/storage"
	"google.golang.org/api/iterator"
	"google.golang.org/api/option"
)

// ACLRule represents an access control rule for a bucket or object.
type ACLRule struct {
	Entity      string       `json:"entity"`
	Role        string       `json:"role"`
	ProjectTeam *ProjectTeam `json:"projectTeam,omitempty"`
}

// ProjectTeam represents GCS project team info inside an ACL rule.
type ProjectTeam struct {
	ProjectNumber string `json:"projectNumber"`
	Team          string `json:"team"`
}

// ObjectAttrs holds metadata about a storage object or directory prefix.
type ObjectAttrs struct {
	Name           string
	Size           int64
	Created        time.Time
	Updated        time.Time
	StorageClass   string
	ContentType    string
	CRC32C         uint32
	MD5            []byte
	Etag           string
	Generation     int64
	Metageneration int64
	ACL            []ACLRule
}

// BucketAttrs holds metadata about a storage bucket.
type BucketAttrs struct {
	Name              string
	StorageClass      string
	Location          string
	VersioningEnabled bool
	RequesterPays     bool
	Created           time.Time
	MetaGeneration    int64
	ACL               []ACLRule
	DefaultObjectACL  []ACLRule
}

// StorageClient defines our interface for interacting with GCS.
type StorageClient interface {
	ListObjects(ctx context.Context, bucket, prefix, delimiter string) ([]*ObjectAttrs, error)
	NewReader(ctx context.Context, bucket, object string) (io.ReadCloser, *ObjectAttrs, error)
	NewWriter(ctx context.Context, bucket, object string) (io.WriteCloser, error)
	ObjectExists(ctx context.Context, bucket, object string) (bool, error)
	CopyObject(ctx context.Context, srcBucket, srcObject, dstBucket, dstObject string) error
	ListBuckets(ctx context.Context, projectID string) ([]string, error)
	BucketAttrs(ctx context.Context, bucket string) (*BucketAttrs, error)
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

func mapACL(rules []storage.ACLRule) []ACLRule {
	var result []ACLRule
	for _, r := range rules {
		var pt *ProjectTeam
		if r.ProjectTeam != nil {
			pt = &ProjectTeam{
				ProjectNumber: r.ProjectTeam.ProjectNumber,
				Team:          r.ProjectTeam.Team,
			}
		}
		result = append(result, ACLRule{
			Entity:      string(r.Entity),
			Role:        string(r.Role),
			ProjectTeam: pt,
		})
	}
	return result
}

func mapObjectAttrs(attrs *storage.ObjectAttrs) *ObjectAttrs {
	if attrs == nil {
		return nil
	}
	return &ObjectAttrs{
		Name:           attrs.Name,
		Size:           attrs.Size,
		Created:        attrs.Created,
		Updated:        attrs.Updated,
		StorageClass:   attrs.StorageClass,
		ContentType:    attrs.ContentType,
		CRC32C:         attrs.CRC32C,
		MD5:            attrs.MD5,
		Etag:           attrs.Etag,
		Generation:     attrs.Generation,
		Metageneration: attrs.Metageneration,
		ACL:            mapACL(attrs.ACL),
	}
}

func mapBucketAttrs(attrs *storage.BucketAttrs) *BucketAttrs {
	if attrs == nil {
		return nil
	}
	return &BucketAttrs{
		Name:              attrs.Name,
		StorageClass:      attrs.StorageClass,
		Location:          attrs.Location,
		VersioningEnabled: attrs.VersioningEnabled,
		RequesterPays:     attrs.RequesterPays,
		Created:           attrs.Created,
		MetaGeneration:    attrs.MetaGeneration,
		ACL:               mapACL(attrs.ACL),
		DefaultObjectACL:  mapACL(attrs.DefaultObjectACL),
	}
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
			results = append(results, mapObjectAttrs(attrs))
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
	return rc, mapObjectAttrs(attrs), nil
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

func (c *realStorageClient) ListBuckets(ctx context.Context, projectID string) ([]string, error) {
	it := c.client.Buckets(ctx, projectID)
	var buckets []string
	for {
		attrs, err := it.Next()
		if err == iterator.Done {
			break
		}
		if err != nil {
			return nil, err
		}
		buckets = append(buckets, attrs.Name)
	}
	return buckets, nil
}

func (c *realStorageClient) BucketAttrs(ctx context.Context, bucket string) (*BucketAttrs, error) {
	attrs, err := c.client.Bucket(bucket).Attrs(ctx)
	if err != nil {
		return nil, err
	}
	return mapBucketAttrs(attrs), nil
}
