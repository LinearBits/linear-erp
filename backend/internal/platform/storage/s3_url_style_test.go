package storage

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/aws/aws-sdk-go-v2/service/s3"
)

type storageRequestTransport func(*http.Request) (*http.Response, error)

func (f storageRequestTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

func TestS3StorageRequestURLStyle(t *testing.T) {
	for _, tc := range []struct{ name, style, host, objectPath string }{
		{"default", "", "storage.example.test", "/erp-files/tenant/company/image.png"},
		{"path", "path", "storage.example.test", "/erp-files/tenant/company/image.png"},
		{"virtual", "virtual", "erp-files.storage.example.test", "/tenant/company/image.png"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			store, err := NewS3Storage(map[string]string{
				"region": "auto", "bucket": "erp-files", "endpoint": "https://storage.example.test",
				"access_key_id": "test-access", "secret_access_key": "test-secret", "url_style": tc.style,
			})
			if err != nil {
				t.Fatal(err)
			}
			var requested bool
			store.client = s3.New(store.client.Options(), func(o *s3.Options) {
				o.HTTPClient = &http.Client{Transport: storageRequestTransport(func(r *http.Request) (*http.Response, error) {
					requested = true
					if r.Method != http.MethodGet || r.URL.Host != tc.host || r.URL.Path != tc.objectPath {
						t.Errorf("request %s %s; expected GET https://%s%s", r.Method, r.URL, tc.host, tc.objectPath)
					}
					if !strings.Contains(r.Header.Get("Authorization"), "/auto/s3/aws4_request") {
						t.Error("request did not use the bucket credential region")
					}
					return &http.Response{StatusCode: http.StatusOK, Header: http.Header{}, Body: io.NopCloser(strings.NewReader("stored")), Request: r}, nil
				})}
			})
			body, err := store.Download(context.Background(), "tenant/company/image.png")
			if err != nil {
				t.Fatal(err)
			}
			defer body.Close()
			data, err := io.ReadAll(body)
			if err != nil || string(data) != "stored" || !requested {
				t.Fatalf("download data=%q requested=%v err=%v", data, requested, err)
			}
		})
	}
	if _, err := NewS3Storage(map[string]string{"bucket": "erp-files", "url_style": "invalid"}); err == nil {
		t.Fatal("invalid URL style accepted")
	}
}
