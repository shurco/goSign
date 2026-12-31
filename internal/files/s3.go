package files

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/url"
	"regexp"
	"strings"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"

	"github.com/shurco/gosign/pkg/netguard"
)

// transport is one for all clients, which are made for every file, so that connections are used again.
// The administrator of the server enters the address: it may be in the internal network.
var transport = netguard.Client(netguard.Internal, 0).Transport

var regionName = regexp.MustCompile(`^[A-Za-z0-9-]*$`)

// CheckAddress tells what is wrong with a region or an endpoint, both of which can be empty. The
// region becomes a part of the host at AWS. A path in the endpoint would be lost without a word.
func CheckAddress(region, endpoint string) error {
	if !regionName.MatchString(region) {
		return errors.New("the region may have only letters, digits and hyphens")
	}
	if endpoint == "" {
		return nil
	}
	u, err := url.Parse(endpoint)
	if err != nil || u.Scheme != "http" && u.Scheme != "https" || u.Host == "" {
		return errors.New("the address of the storage is not a valid URL")
	}
	if u.User != nil || strings.Trim(u.Path, "/") != "" || u.RawQuery != "" || u.Fragment != "" {
		return errors.New("the address of the storage may have only a host and a port")
	}
	return nil
}

type s3Bucket struct {
	client *minio.Client
	bucket string
}

func newS3(cfg Config) (s3Bucket, error) {
	if err := CheckAddress(cfg.Region, cfg.Endpoint); err != nil {
		return s3Bucket{}, err
	}
	region := cmp.Or(cfg.Region, "us-east-1")
	endpoint, err := url.Parse(cmp.Or(cfg.Endpoint, fmt.Sprintf("https://s3.%s.amazonaws.com", region)))
	if err != nil {
		return s3Bucket{}, errors.New("the address of the storage is not a valid URL")
	}

	client, err := minio.New(endpoint.Host, &minio.Options{
		Creds:     credentials.NewStaticV4(cfg.AccessKeyID, cfg.SecretAccessKey, ""),
		Secure:    endpoint.Scheme == "https",
		Region:    region,
		Transport: transport,
		// The library tries ten times by default. The person who checks the settings waits for the answer.
		MaxRetries: 1,
	})
	if err != nil {
		return s3Bucket{}, fmt.Errorf("failed to create S3 client: %w", err)
	}
	return s3Bucket{client: client, bucket: cfg.Bucket}, nil
}

func (s s3Bucket) put(ctx context.Context, key, mime string, data []byte) error {
	// The size must be the real one: with -1 the library takes 500 MB of memory for a part.
	_, err := s.client.PutObject(ctx, s.bucket, key, bytes.NewReader(data), int64(len(data)), minio.PutObjectOptions{ContentType: mime})
	return err
}

func (s s3Bucket) get(ctx context.Context, key string, limit int64) ([]byte, error) {
	object, err := s.client.GetObject(ctx, s.bucket, key, minio.GetObjectOptions{})
	if err != nil {
		return nil, err
	}
	defer func() { _ = object.Close() }()

	data, err := io.ReadAll(io.LimitReader(object, limit)) // the refusal of the server comes here
	if minio.ToErrorResponse(err).Code == "NoSuchKey" {
		return nil, fmt.Errorf("%w: %w", fs.ErrNotExist, err)
	}
	return data, err
}

func (s s3Bucket) delete(ctx context.Context, key string) error {
	return s.client.RemoveObject(ctx, s.bucket, key, minio.RemoveObjectOptions{})
}
