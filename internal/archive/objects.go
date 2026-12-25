package archive

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/url"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
)

type Objects interface {
	PutFile(ctx context.Context, key string, path string) error
	PutBytes(ctx context.Context, key string, data []byte) error
	GetFile(ctx context.Context, key string, path string) error
	GetBytes(ctx context.Context, key string) ([]byte, error)
	Exists(ctx context.Context, key string) (bool, error)
	List(ctx context.Context, prefix string) ([]string, error)
	Remove(ctx context.Context, key string) error
}

type R2 struct {
	client *minio.Client
	bucket string
}

func NewR2(endpoint string, accessKeyID string, secretAccessKey string, bucket string) (*R2, error) {
	parsed, err := url.Parse(endpoint)
	if err != nil {
		return nil, fmt.Errorf("archive: R2 endpoint: %w", err)
	}
	client, err := minio.New(parsed.Host, &minio.Options{
		Creds:        credentials.NewStaticV4(accessKeyID, secretAccessKey, ""),
		Secure:       parsed.Scheme == "https",
		Region:       "auto",
		BucketLookup: minio.BucketLookupPath,
	})
	if err != nil {
		return nil, fmt.Errorf("archive: R2 client: %w", err)
	}
	return &R2{client: client, bucket: bucket}, nil
}

func (r *R2) PutFile(ctx context.Context, key string, path string) error {
	if _, err := r.client.FPutObject(ctx, r.bucket, key, path, minio.PutObjectOptions{}); err != nil {
		return fmt.Errorf("archive: put %s: %w", key, err)
	}
	return nil
}

func (r *R2) PutBytes(ctx context.Context, key string, data []byte) error {
	if _, err := r.client.PutObject(ctx, r.bucket, key, bytes.NewReader(data), int64(len(data)), minio.PutObjectOptions{}); err != nil {
		return fmt.Errorf("archive: put %s: %w", key, err)
	}
	return nil
}

func (r *R2) GetFile(ctx context.Context, key string, path string) error {
	if err := r.client.FGetObject(ctx, r.bucket, key, path, minio.GetObjectOptions{}); err != nil {
		return fmt.Errorf("archive: get %s: %w", key, err)
	}
	return nil
}

func (r *R2) GetBytes(ctx context.Context, key string) ([]byte, error) {
	object, err := r.client.GetObject(ctx, r.bucket, key, minio.GetObjectOptions{})
	if err != nil {
		return nil, fmt.Errorf("archive: get %s: %w", key, err)
	}
	defer object.Close()
	data, err := io.ReadAll(object)
	if err != nil {
		return nil, fmt.Errorf("archive: get %s: %w", key, err)
	}
	return data, nil
}

func (r *R2) Exists(ctx context.Context, key string) (bool, error) {
	_, err := r.client.StatObject(ctx, r.bucket, key, minio.StatObjectOptions{})
	if err == nil {
		return true, nil
	}
	if minio.ToErrorResponse(err).Code == minio.NoSuchKey {
		return false, nil
	}
	return false, fmt.Errorf("archive: stat %s: %w", key, err)
}

func (r *R2) List(ctx context.Context, prefix string) ([]string, error) {
	var keys []string
	for object := range r.client.ListObjects(ctx, r.bucket, minio.ListObjectsOptions{Prefix: prefix, Recursive: true}) {
		if object.Err != nil {
			return nil, fmt.Errorf("archive: list %s: %w", prefix, object.Err)
		}
		keys = append(keys, object.Key)
	}
	return keys, nil
}

func (r *R2) Remove(ctx context.Context, key string) error {
	if err := r.client.RemoveObject(ctx, r.bucket, key, minio.RemoveObjectOptions{}); err != nil {
		return fmt.Errorf("archive: remove %s: %w", key, err)
	}
	return nil
}
