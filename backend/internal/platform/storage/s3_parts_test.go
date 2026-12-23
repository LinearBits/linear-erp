package storage

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
)

// partStore is an S3 endpoint that takes objects whole or in parts.
type partStore struct {
	mu       sync.Mutex
	objects  map[string][]byte
	uploads  map[string]map[string][]byte // upload → part number → bytes
	started  int
	failPart string
}

func (s *partStore) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	q, key := r.URL.Query(), strings.TrimPrefix(r.URL.Path, "/bucket/")
	body, _ := io.ReadAll(r.Body)
	upload := q.Get("uploadId")
	switch {
	case r.Method == http.MethodGet && q.Has("uploads"):
		_, _ = io.WriteString(w, `<ListMultipartUploadsResult>`)
		for id := range s.uploads {
			_, _ = fmt.Fprintf(w, `<Upload><Key>%s</Key><UploadId>%s</UploadId></Upload>`, q.Get("prefix"), id)
		}
		_, _ = io.WriteString(w, `</ListMultipartUploadsResult>`)
	case r.Method == http.MethodPost && q.Has("uploads"):
		s.started++
		id := fmt.Sprintf("upload-%d", s.started)
		s.uploads[id] = map[string][]byte{}
		_, _ = fmt.Fprintf(w, `<InitiateMultipartUploadResult><UploadId>%s</UploadId></InitiateMultipartUploadResult>`, id)
	case r.Method == http.MethodPut && upload != "":
		if q.Get("partNumber") == s.failPart {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		s.uploads[upload][q.Get("partNumber")] = body
		w.Header().Set("ETag", `"`+q.Get("partNumber")+`"`)
		w.Header().Set("x-amz-checksum-crc32", r.Header.Get("x-amz-checksum-crc32"))
	case r.Method == http.MethodPost && upload != "":
		var done struct {
			Part []struct {
				PartNumber    string
				ETag          string
				ChecksumCRC32 string
			}
		}
		if err := xml.Unmarshal(body, &done); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		var whole []byte
		for _, part := range done.Part {
			if part.ETag != `"`+part.PartNumber+`"` || part.ChecksumCRC32 == "" {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			whole = append(whole, s.uploads[upload][part.PartNumber]...)
		}
		s.objects[key] = whole
		delete(s.uploads, upload)
		_, _ = io.WriteString(w, `<CompleteMultipartUploadResult></CompleteMultipartUploadResult>`)
	case r.Method == http.MethodDelete && upload != "":
		delete(s.uploads, upload)
		w.WriteHeader(http.StatusNoContent)
	case r.Method == http.MethodPut:
		s.objects[key] = body
	default:
		w.WriteHeader(http.StatusNotImplemented)
	}
}

func partStorage(t *testing.T, fake *partStore) *S3Storage {
	t.Helper()
	server := httptest.NewServer(fake)
	t.Cleanup(server.Close)
	store, err := NewS3Storage(map[string]string{
		"bucket": "bucket", "endpoint": server.URL, "access_key_id": "test", "secret_access_key": "test", // #nosec G101 -- a local test server
	})
	if err != nil {
		t.Fatal(err)
	}
	store.partSize = 1000
	return store
}

func tempFile(t *testing.T, content []byte) *os.File {
	t.Helper()
	file, err := os.CreateTemp(t.TempDir(), "copy")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = file.Close() })
	if _, err := file.Write(content); err != nil {
		t.Fatal(err)
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		t.Fatal(err)
	}
	return file
}

func TestS3StoresALargeFileInParts(t *testing.T) {
	content := bytes.Repeat([]byte("0123456789"), 251) // two whole parts and a rest
	fake := &partStore{objects: map[string][]byte{}, uploads: map[string]map[string][]byte{"left-behind": {}}}
	store := partStorage(t, fake)
	if err := store.Upload(t.Context(), "copies/a.zip", tempFile(t, content), "application/zip"); err != nil {
		t.Fatal(err)
	}
	if got := fake.objects["copies/a.zip"]; !bytes.Equal(got, content) {
		t.Fatalf("stored %d bytes, want %d", len(got), len(content))
	}
	if fake.started != 1 || len(fake.uploads) != 0 {
		t.Fatalf("%d uploads started, %d left open: the one an earlier try left should be gone too", fake.started, len(fake.uploads))
	}

	// A file that fits one part still goes in one request.
	if err := store.Upload(t.Context(), "small.zip", tempFile(t, content[:1000]), "application/zip"); err != nil {
		t.Fatal(err)
	}
	if fake.started != 1 || len(fake.objects["small.zip"]) != 1000 {
		t.Fatalf("%d uploads in parts, the small file has %d bytes", fake.started, len(fake.objects["small.zip"]))
	}
}

func TestS3LeavesNothingOfAFileThatFailed(t *testing.T) {
	fake := &partStore{objects: map[string][]byte{}, uploads: map[string]map[string][]byte{}, failPart: "2"}
	store := partStorage(t, fake)
	err := store.Upload(t.Context(), "copies/a.zip", tempFile(t, make([]byte, 2500)), "application/zip")
	if err == nil || !strings.Contains(err.Error(), "part 2") {
		t.Fatalf("err = %v", err)
	}
	if len(fake.objects) != 0 || len(fake.uploads) != 0 {
		t.Fatalf("left %d objects and %d open uploads", len(fake.objects), len(fake.uploads))
	}
}

func TestS3PartsOfAVeryLargeFileStayUnderTheLimit(t *testing.T) {
	for _, size := range []int64{5 << 30, 640 << 30, 5 << 40} {
		part := partSizeFor(size, s3PartSize)
		if parts := (size + part - 1) / part; parts > s3MaxParts || part > 5<<30 {
			t.Fatalf("%d bytes: %d parts of %d", size, parts, part)
		}
	}
}
