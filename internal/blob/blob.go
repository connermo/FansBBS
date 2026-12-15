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
	// links handed to them; Endpoint when empty. "origin" signs them for
	// the address the browser reached the site at, for a site that passes
	// /<bucket>/ on to the storage itself, keeping the Host header.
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
	// sameOrigin signs links for the site's own address, as given to
	// GetURL and PutURL.
	sameOrigin bool
	config     Config
}

// ErrNotFound means there is no object under the key.
var ErrNotFound = errors.New("no such object")

// ErrTooLarge is returned when an object is larger than was asked for.
var ErrTooLarge = errors.New("object too large")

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
	if public == "" || public == "origin" {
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
	return &Store{client: client, signer: signer, bucket: c.Bucket, sameOrigin: c.PublicEndpoint == "origin", config: c}, nil
}

// signerFor is the client that signs links for a browser that reached the
// site at origin, scheme://host[:port]. Making one does not touch the
// network, the region being known.
func (s *Store) signerFor(origin string) (*minio.Client, error) {
	if !s.sameOrigin {
		return s.signer, nil
	}
	u, err := url.Parse(origin)
	if err != nil || u.Host == "" {
		return s.signer, nil
	}
	c := s.config
	c.Insecure = u.Scheme != "https"
	return newClient(u.Host, c)
}

func (s *Store) signedLink(signer *minio.Client, u *url.URL) string {
	// A per-request signer signs the browser-facing Host. Return a path so
	// TLS termination proxies cannot send an HTTPS page to an HTTP URL.
	if signer != s.signer {
		return u.RequestURI()
	}
	return u.String()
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

// Get reads the object under key, up to limit bytes.
func (s *Store) Get(ctx context.Context, key string, limit int64) ([]byte, error) {
	obj, err := s.client.GetObject(ctx, s.bucket, key, minio.GetObjectOptions{})
	if err != nil {
		return nil, err
	}
	defer obj.Close()
	data, err := io.ReadAll(io.LimitReader(obj, limit+1))
	if minio.ToErrorResponse(err).Code == "NoSuchKey" {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, ErrTooLarge
	}
	return data, nil
}

// Open streams an object through the application, without issuing a public URL.
func (s *Store) Open(ctx context.Context, key string) (*minio.Object, error) {
	obj, err := s.client.GetObject(ctx, s.bucket, key, minio.GetObjectOptions{})
	if err != nil {
		return nil, err
	}
	if _, err := obj.Stat(); err != nil {
		obj.Close()
		return nil, err
	}
	return obj, nil
}

func (s *Store) Delete(ctx context.Context, key string) error {
	return s.client.RemoveObject(ctx, s.bucket, key, minio.RemoveObjectOptions{})
}

// GetURL is a link that serves the object for ttl, with the given type
// and, when disposition is set, Content-Disposition. origin is where the
// browser reached the site.
func (s *Store) GetURL(ctx context.Context, origin, key, contentType, disposition string, ttl time.Duration) (string, error) {
	params := url.Values{}
	params.Set("response-content-type", contentType)
	if disposition != "" {
		params.Set("response-content-disposition", disposition)
	}
	signer, err := s.signerFor(origin)
	if err != nil {
		return "", err
	}
	u, err := signer.PresignedGetObject(ctx, s.bucket, key, ttl, params)
	if err != nil {
		return "", err
	}
	return s.signedLink(signer, u), nil
}

// PutURL is a link a browser that reached the site at origin may PUT the
// object to, for ttl.
func (s *Store) PutURL(ctx context.Context, origin, key string, ttl time.Duration) (string, error) {
	signer, err := s.signerFor(origin)
	if err != nil {
		return "", err
	}
	u, err := signer.PresignedPutObject(ctx, s.bucket, key, ttl)
	if err != nil {
		return "", err
	}
	return s.signedLink(signer, u), nil
}

// Promote copies exactly the object that was inspected. A later PUT to the
// signed staging address cannot replace the published file.
func (s *Store) Promote(ctx context.Context, from, to, etag string) error {
	_, err := s.client.CopyObject(ctx, minio.CopyDestOptions{Bucket: s.bucket, Object: to}, minio.CopySrcOptions{Bucket: s.bucket, Object: from, MatchETag: etag})
	return err
}
