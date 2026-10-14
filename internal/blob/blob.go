// Package blob keeps uploaded files in S3-compatible object storage: AWS
// S3, MinIO, Cloudflare R2, Aliyun OSS, SeaweedFS and the like.
package blob

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/url"
	"time"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
)

type Config struct {
	// Endpoint is host[:port] as the server reaches it.
	Endpoint string
	// PublicEndpoint is host[:port] as browsers reach it, for the signed
	// links handed to them; Endpoint when empty.
	PublicEndpoint string
	Bucket         string
	AccessKey      string
	SecretKey      string
	Region         string
	// Insecure talks plain HTTP, for storage on the same host.
	Insecure bool
}

// Store holds files under keys in one bucket.
type Store struct {
	client *minio.Client // for the server's own requests
	signer *minio.Client // for links that browsers follow
	bucket string
}

// ErrNotFound means there is no object under the key.
var ErrNotFound = errors.New("no such object")

func newClient(endpoint string, c Config) (*minio.Client, error) {
	return minio.New(endpoint, &minio.Options{
		Creds:  credentials.NewStaticV4(c.AccessKey, c.SecretKey, ""),
		Secure: !c.Insecure,
		// A region given up front spares a lookup, which the public
		// endpoint may not answer from the server.
		Region:       c.Region,
		BucketLookup: minio.BucketLookupPath,
	})
}

// Open connects to the bucket, making it if it does not exist yet.
func Open(ctx context.Context, c Config) (*Store, error) {
	if c.Region == "" {
		c.Region = "us-east-1"
	}
	client, err := newClient(c.Endpoint, c)
	if err != nil {
		return nil, err
	}
	public := c.PublicEndpoint
	if public == "" {
		public = c.Endpoint
	}
	signer, err := newClient(public, c)
	if err != nil {
		return nil, err
	}
	exists, err := client.BucketExists(ctx, c.Bucket)
	if err != nil {
		return nil, fmt.Errorf("bucket %s: %w", c.Bucket, err)
	}
	if !exists {
		if err := client.MakeBucket(ctx, c.Bucket, minio.MakeBucketOptions{Region: c.Region}); err != nil {
			return nil, fmt.Errorf("make bucket %s: %w", c.Bucket, err)
		}
	}
	return &Store{client: client, signer: signer, bucket: c.Bucket}, nil
}

// Put stores size bytes from r under key.
func (s *Store) Put(ctx context.Context, key string, r io.Reader, size int64, contentType string) error {
	_, err := s.client.PutObject(ctx, s.bucket, key, r, size, minio.PutObjectOptions{ContentType: contentType})
	return err
}

// Size returns the size of the object under key.
func (s *Store) Size(ctx context.Context, key string) (int64, error) {
	info, err := s.client.StatObject(ctx, s.bucket, key, minio.StatObjectOptions{})
	if err != nil {
		if minio.ToErrorResponse(err).Code == "NoSuchKey" {
			return 0, ErrNotFound
		}
		return 0, err
	}
	return info.Size, nil
}

func (s *Store) Delete(ctx context.Context, key string) error {
	return s.client.RemoveObject(ctx, s.bucket, key, minio.RemoveObjectOptions{})
}

// GetURL is a link that serves the object for ttl, with the given type
// and, when disposition is set, Content-Disposition.
func (s *Store) GetURL(ctx context.Context, key, contentType, disposition string, ttl time.Duration) (string, error) {
	params := url.Values{}
	params.Set("response-content-type", contentType)
	if disposition != "" {
		params.Set("response-content-disposition", disposition)
	}
	u, err := s.signer.PresignedGetObject(ctx, s.bucket, key, ttl, params)
	if err != nil {
		return "", err
	}
	return u.String(), nil
}

// PutURL is a link a browser may PUT the object to, for ttl.
func (s *Store) PutURL(ctx context.Context, key string, ttl time.Duration) (string, error) {
	u, err := s.signer.PresignedPutObject(ctx, s.bucket, key, ttl)
	if err != nil {
		return "", err
	}
	return u.String(), nil
}
