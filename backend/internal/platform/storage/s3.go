package storage

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"path"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	awshttp "github.com/aws/aws-sdk-go-v2/aws/transport/http"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

// S3Storage implements Storage using AWS S3 or an S3-compatible endpoint (e.g. MinIO, LocalStack).
type S3Storage struct {
	client *s3.Client
	bucket string
	prefix string
	// partSize is s3PartSize outside tests.
	partSize int64
}

const s3ResponseHeaderTimeout = 30 * time.Second

// NewS3Storage creates an S3-backed Storage. Config keys: region (required), bucket (required),
// prefix (optional object key prefix), endpoint (optional, for MinIO/LocalStack), access_key_id and
// secret_access_key (optional; if unset, uses env/default chain).
func NewS3Storage(cfg map[string]string) (*S3Storage, error) {
	region := cfg["region"]
	bucket := cfg["bucket"]
	if bucket == "" {
		return nil, fmt.Errorf("s3 storage: bucket is required")
	}
	if region == "" {
		region = "us-east-1"
	}
	prefix := strings.Trim(strings.TrimSpace(cfg["prefix"]), "/")
	if prefix != "" {
		prefix += "/"
	}
	endpoint := cfg["endpoint"]
	usePathStyle := true
	switch style := strings.ToLower(strings.TrimSpace(cfg["url_style"])); style {
	case "", "path":
	case "virtual":
		usePathStyle = false
	default:
		return nil, fmt.Errorf("s3 storage: url_style must be path or virtual")
	}

	// Operations are bounded by their caller's context; the transport bounds
	// dial/TLS (SDK defaults) and waiting for response headers, so a stalled
	// S3 endpoint cannot hold a request or job until its outer deadline.
	httpClient := awshttp.NewBuildableClient().WithTransportOptions(func(tr *http.Transport) {
		tr.ResponseHeaderTimeout = s3ResponseHeaderTimeout
	})
	opts := []func(*config.LoadOptions) error{
		config.WithRegion(region),
		config.WithHTTPClient(httpClient),
	}
	if accessKey := cfg["access_key_id"]; accessKey != "" {
		secretKey := cfg["secret_access_key"]
		opts = append(
			opts,
			config.WithCredentialsProvider(credentials.NewStaticCredentialsProvider(accessKey, secretKey, "")),
		)
	}

	ctx, cancel := context.WithTimeout(logging.RootContext("storage", "s3_config"), 10*time.Second)
	defer cancel()

	loaded, err := config.LoadDefaultConfig(ctx, opts...)
	if err != nil {
		err = fmt.Errorf("s3 config: %w", err)
		logging.LogInfraFailure(ctx, "storage.s3.config_failed", "storage.NewS3Storage", "load_config", err)
		return nil, err
	}

	clientOpts := []func(*s3.Options){
		func(o *s3.Options) {
			o.UsePathStyle = usePathStyle
		},
	}
	if endpoint != "" {
		clientOpts = append(clientOpts, func(o *s3.Options) {
			o.BaseEndpoint = aws.String(endpoint)
		})
	}

	client := s3.NewFromConfig(loaded, clientOpts...)
	return &S3Storage{
		client:   client,
		bucket:   bucket,
		prefix:   prefix,
		partSize: s3PartSize,
	}, nil
}

// objectKey joins a caller's key under the bucket prefix. A key that would
// climb out of the prefix ("..", an absolute path) or names nothing is
// refused: falling back to the bare prefix would act on another object.
func (s *S3Storage) objectKey(key string) (string, error) {
	cleaned := path.Clean(strings.TrimSpace(key))
	if cleaned == "." || cleaned == "" || strings.Contains(cleaned, "..") || strings.HasPrefix(cleaned, "/") {
		return "", apperr.BadRequest("invalid storage key")
	}
	return s.prefix + cleaned, nil
}

func (s *S3Storage) Upload(ctx context.Context, key string, reader io.Reader, contentType string) error {
	objKey, err := s.objectKey(key)
	if err != nil {
		return err
	}
	large, err := s.largeFile(reader)
	if err != nil {
		return fmt.Errorf("s3 read the file: %w", err)
	}
	if large != nil {
		if err := s.uploadParts(ctx, objKey, large, contentType); err != nil {
			err = fmt.Errorf("s3 upload in parts: %w", err)
			logging.LogInfraFailure(ctx, "storage.s3.put_failed", "storage.S3Storage.Upload", "upload_parts", err)
			return err
		}
		return nil
	}
	_, err = s.client.PutObject(ctx, &s3.PutObjectInput{
		Bucket:      aws.String(s.bucket),
		Key:         aws.String(objKey),
		Body:        reader,
		ContentType: aws.String(contentType),
	})
	if err != nil {
		err = fmt.Errorf("s3 put object: %w", err)
		logging.LogInfraFailure(ctx, "storage.s3.put_failed", "storage.S3Storage.Upload", "put_object", err)
		return err
	}
	return nil
}

func (s *S3Storage) Download(ctx context.Context, key string) (io.ReadCloser, error) {
	objKey, err := s.objectKey(key)
	if err != nil {
		return nil, err
	}
	out, err := s.client.GetObject(ctx, &s3.GetObjectInput{
		Bucket: aws.String(s.bucket),
		Key:    aws.String(objKey),
	})
	if err != nil {
		err = fmt.Errorf("s3 get object: %w", err)
		logging.LogInfraFailure(ctx, "storage.s3.get_failed", "storage.S3Storage.Download", "get_object", err)
		return nil, err
	}
	return out.Body, nil
}

func (s *S3Storage) Delete(ctx context.Context, key string) error {
	objKey, err := s.objectKey(key)
	if err != nil {
		return err
	}
	_, err = s.client.DeleteObject(ctx, &s3.DeleteObjectInput{
		Bucket: aws.String(s.bucket),
		Key:    aws.String(objKey),
	})
	if err != nil {
		err = fmt.Errorf("s3 delete object: %w", err)
		logging.LogInfraFailure(ctx, "storage.s3.delete_failed", "storage.S3Storage.Delete", "delete_object", err)
		return err
	}
	return nil
}

func (s *S3Storage) List(ctx context.Context, prefix string) ([]Object, error) {
	folder, err := folderPrefix(prefix)
	if err != nil {
		return nil, err
	}
	pages := s3.NewListObjectsV2Paginator(s.client, &s3.ListObjectsV2Input{
		Bucket: aws.String(s.bucket),
		Prefix: aws.String(s.prefix + folder + "/"),
	})
	var out []Object
	for pages.HasMorePages() {
		page, err := pages.NextPage(ctx)
		if err != nil {
			err = fmt.Errorf("s3 list objects: %w", err)
			logging.LogInfraFailure(ctx, "storage.s3.list_failed", "storage.S3Storage.List", "list_objects", err)
			return nil, err
		}
		for _, object := range page.Contents {
			out = append(out, Object{Key: strings.TrimPrefix(aws.ToString(object.Key), s.prefix), Size: aws.ToInt64(object.Size)})
		}
	}
	return out, nil
}
