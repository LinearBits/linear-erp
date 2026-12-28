package http

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"os"
	"path"
	"strings"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

// uploadType is an allowed upload: the content type it is stored and served
// with, and what the first bytes must sniff as (empty: anything but HTML).
type uploadType struct {
	contentType string
	sniff       []string
}

// uploadTypes is the upload allowlist, by lower-case extension. SVG and HTML
// are never allowed: served from the API origin they could run script.
var uploadTypes = map[string]uploadType{
	".jpg":  {"image/jpeg", []string{"image/jpeg"}},
	".jpeg": {"image/jpeg", []string{"image/jpeg"}},
	".png":  {"image/png", []string{"image/png"}},
	".gif":  {"image/gif", []string{"image/gif"}},
	".webp": {"image/webp", []string{"image/webp"}},
	".pdf":  {"application/pdf", []string{"application/pdf"}},
	".csv":  {"text/csv", []string{"text/plain; charset=utf-8", "text/plain; charset=utf-16be", "text/plain; charset=utf-16le"}},
	".txt":  {"text/plain", []string{"text/plain; charset=utf-8", "text/plain; charset=utf-16be", "text/plain; charset=utf-16le"}},
	".xlsx": {"application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", []string{"application/zip"}},
	".docx": {"application/vnd.openxmlformats-officedocument.wordprocessingml.document", []string{"application/zip"}},
	".mp3":  {"audio/mpeg", []string{"audio/mpeg"}},
	".wav":  {"audio/wav", []string{"audio/wave"}},
	".ogg":  {"audio/ogg", []string{"application/ogg"}},
}

// Upload is one uploaded file whose type was checked against its content,
// spooled to a temporary file: storage gets a seekable body of known size, and
// memory use stays flat whatever the upload size. Close removes it.
type Upload struct {
	File        *os.File
	Name        string
	ContentType string
	Size        int64
	SHA256      string
}

// Close removes the temporary file.
func (u *Upload) Close() {
	_ = u.File.Close()
	//nolint:gosec // G703: removing server-created temp upload file.
	_ = os.Remove(u.File.Name())
}

// ReadUpload reads the "file" field of a multipart request of at most maxBytes.
func ReadUpload(w http.ResponseWriter, r *http.Request, maxBytes int64) (*Upload, error) {
	r.Body = http.MaxBytesReader(w, r.Body, maxBytes)
	part, err := uploadPart(r)
	if err != nil {
		return nil, err
	}
	defer part.Close()

	name := part.FileName()
	body := bufio.NewReaderSize(part, 512)
	head, err := body.Peek(512)
	if err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, bufio.ErrBufferFull) {
		return nil, uploadReadError(err)
	}
	if err := AllowedUpload(name, head); err != nil {
		return nil, err
	}
	tmp, err := os.CreateTemp("", "upload-*")
	if err != nil {
		return nil, apperr.Internal("upload failed", err)
	}
	up := &Upload{File: tmp, Name: name, ContentType: uploadTypes[strings.ToLower(path.Ext(name))].contentType}
	sum := sha256.New()
	if up.Size, err = io.Copy(io.MultiWriter(tmp, sum), body); err != nil {
		up.Close()
		return nil, uploadReadError(err)
	}
	if _, err := tmp.Seek(0, io.SeekStart); err != nil {
		up.Close()
		return nil, apperr.Internal("upload failed", err)
	}
	up.SHA256 = hex.EncodeToString(sum.Sum(nil))
	return up, nil
}

// AllowedUpload returns nil when filename and sniffed bytes match the public
// upload allowlist. Legacy .xls/.doc are not on the list because they have no
// positive magic-byte check.
func AllowedUpload(filename string, head []byte) error {
	ext := strings.ToLower(path.Ext(filename))
	kind, ok := uploadTypes[ext]
	if !ok {
		return apperr.Validation("this file type is not allowed")
	}
	if !sniffMatches(kind, head) {
		return apperr.Validation("the file content does not match its extension")
	}
	return nil
}

// uploadPart returns the "file" part of a multipart request, streamed: the
// body is never buffered in memory or spilled to disk.
func uploadPart(r *http.Request) (interface {
	io.ReadCloser
	FileName() string
}, error) {
	mr, err := r.MultipartReader()
	if err != nil {
		return nil, apperr.Validation("expected a multipart/form-data upload")
	}
	for {
		part, err := mr.NextPart()
		if err != nil {
			if errors.Is(err, io.EOF) {
				return nil, apperr.Validation("the upload has no file field")
			}
			return nil, uploadReadError(err)
		}
		if part.FormName() == "file" && part.FileName() != "" {
			return part, nil
		}
		_ = part.Close()
	}
}

func uploadReadError(err error) error {
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		return apperr.PayloadTooLarge("file too large")
	}
	return apperr.Validation("invalid multipart upload")
}

func sniffMatches(kind uploadType, head []byte) bool {
	detected := http.DetectContentType(head)
	if len(kind.sniff) == 0 {
		return !strings.HasPrefix(detected, "text/html") && !strings.HasPrefix(detected, "text/xml")
	}
	for _, want := range kind.sniff {
		if detected == want {
			return true
		}
	}
	return false
}
