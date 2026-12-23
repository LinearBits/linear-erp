package storage

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"

	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

const (
	// S3 takes at most 5 GiB in one request and 10,000 parts of one object. A
	// file above s3PartSize goes in parts, which also means that a dropped
	// connection repeats one part and not the file.
	s3PartSize   = 64 << 20
	s3MaxParts   = 10_000
	s3AbandonFor = 30 * time.Second
)

// sizedFile is a body that can be sent in parts, such as an *os.File.
type sizedFile interface {
	io.ReaderAt
	io.Seeker
}

// largeFile is what is left to read of reader when it is a file above one
// part, and nil otherwise.
func (s *S3Storage) largeFile(reader io.Reader) (*io.SectionReader, error) {
	file, ok := reader.(sizedFile)
	if !ok {
		return nil, nil
	}
	start, err := file.Seek(0, io.SeekCurrent)
	if err != nil {
		return nil, err
	}
	end, err := file.Seek(0, io.SeekEnd)
	if err != nil {
		return nil, err
	}
	if _, err := file.Seek(start, io.SeekStart); err != nil {
		return nil, err
	}
	if end-start <= s.partSize {
		return nil, nil
	}
	return io.NewSectionReader(file, start, end-start), nil
}

func partSizeFor(total, usual int64) int64 {
	return max(usual, (total+s3MaxParts-1)/s3MaxParts)
}

// uploadParts stores file as one object, in parts. The object appears only when
// every part is there; a failure takes the parts away again.
func (s *S3Storage) uploadParts(ctx context.Context, key string, file *io.SectionReader, contentType string) (err error) {
	s.abandonParts(ctx, key)
	upload, err := s.client.CreateMultipartUpload(ctx, &s3.CreateMultipartUploadInput{
		Bucket: aws.String(s.bucket), Key: aws.String(key), ContentType: aws.String(contentType),
	})
	if err != nil {
		return fmt.Errorf("start: %w", err)
	}
	defer func() {
		if err != nil {
			err = errors.Join(err, s.abandon(ctx, key, upload.UploadId))
		}
	}()
	size := partSizeFor(file.Size(), s.partSize)
	var parts []types.CompletedPart
	for at := int64(0); at < file.Size(); at += size {
		number := aws.Int32(int32(len(parts) + 1)) // #nosec G115 -- at most s3MaxParts
		part, err := s.client.UploadPart(ctx, &s3.UploadPartInput{
			Bucket: aws.String(s.bucket), Key: aws.String(key), UploadId: upload.UploadId, PartNumber: number,
			Body: io.NewSectionReader(file, at, min(size, file.Size()-at)),
		})
		if err != nil {
			return fmt.Errorf("part %d: %w", *number, err)
		}
		// The checksums the SDK sent with a part have to be named again here.
		parts = append(parts, types.CompletedPart{
			ETag: part.ETag, PartNumber: number, ChecksumCRC32: part.ChecksumCRC32, ChecksumCRC32C: part.ChecksumCRC32C,
			ChecksumCRC64NVME: part.ChecksumCRC64NVME, ChecksumSHA1: part.ChecksumSHA1, ChecksumSHA256: part.ChecksumSHA256,
		})
	}
	if _, err := s.client.CompleteMultipartUpload(ctx, &s3.CompleteMultipartUploadInput{
		Bucket: aws.String(s.bucket), Key: aws.String(key), UploadId: upload.UploadId,
		MultipartUpload: &types.CompletedMultipartUpload{Parts: parts},
	}); err != nil {
		return fmt.Errorf("finish: %w", err)
	}
	return nil
}

func (s *S3Storage) abandon(ctx context.Context, key string, uploadID *string) error {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), s3AbandonFor)
	defer cancel()
	_, err := s.client.AbortMultipartUpload(ctx, &s3.AbortMultipartUploadInput{
		Bucket: aws.String(s.bucket), Key: aws.String(key), UploadId: uploadID,
	})
	return err
}

// abandonParts removes what an earlier try at the same object left when its
// server stopped: parts that no listing shows and that are paid for. A store
// that does not allow it is not a reason to refuse the file.
func (s *S3Storage) abandonParts(ctx context.Context, key string) {
	left, err := s.client.ListMultipartUploads(ctx, &s3.ListMultipartUploadsInput{Bucket: aws.String(s.bucket), Prefix: aws.String(key)})
	if err == nil {
		for _, upload := range left.Uploads {
			if aws.ToString(upload.Key) == key {
				err = errors.Join(err, s.abandon(ctx, key, upload.UploadId))
			}
		}
	}
	if err != nil {
		logging.InfraEvent(ctx, slog.LevelWarn, "storage.s3.parts_left", logging.ErrorAttr(err))
	}
}
