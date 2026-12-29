package openapicontract

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"image"
	"image/png"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
)

const (
	savedTemplatesPath = "/api/v1/templates/saved"
	workflowTenantPath = "/api/v1/workflow/tenants/{tenantId}"
	workflowPath       = workflowTenantPath + "/workflows"
)

// Only the dependency and publication probes need a real draft. Keep the
// other workflow mutations on their own invalid IDs, then delete our draft.
func workflowFixtureStage(op Operation) int {
	switch op.PathTemplate {
	case workflowPath + "/{id}/dependencies", workflowPath + "/{id}/publish":
		return 1
	case workflowPath + "/{id}":
		if op.Method == http.MethodDelete {
			return 2
		}
	}
	return 0
}

func prepareRequest(req *http.Request, headers map[string]string, hasJSONBody bool) error {
	applyTransportHeaders(req.Header, headers, req.URL.Path, hasJSONBody)
	if req.URL.Path != "/api/v1/ai/bill/files" {
		return nil
	}
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	file, err := form.CreateFormFile("file", "bill.png")
	if err != nil {
		return err
	}
	if err := png.Encode(file, image.NewGray(image.Rect(0, 0, 8, 8))); err != nil {
		return err
	}
	if err := form.Close(); err != nil {
		return err
	}
	req.Header.Set("Content-Type", form.FormDataContentType())
	req.ContentLength = int64(body.Len())
	req.Body = io.NopCloser(&body)
	return nil
}

func isEventStream(path string) bool {
	return strings.HasSuffix(path, "/events/stream")
}

// The stream sends a connected frame on subscription, then stays open.
type streamRecorder struct {
	*httptest.ResponseRecorder
	cancel context.CancelFunc
}

func (r streamRecorder) Flush() {
	r.ResponseRecorder.Flush()
	r.cancel()
}

func readStreamFrame(body io.Reader) ([]byte, error) {
	reader := bufio.NewReader(io.LimitReader(body, 4096))
	var frame bytes.Buffer
	for {
		line, err := reader.ReadString('\n')
		if err != nil {
			return nil, err
		}
		frame.WriteString(line)
		if strings.TrimSpace(line) == "" {
			return frame.Bytes(), nil
		}
	}
}

func validateStream(header http.Header, body []byte) error {
	if !strings.HasPrefix(header.Get("Content-Type"), "text/event-stream") || !bytes.Equal(body, []byte(": connected\n\n")) {
		return errors.New("expected the initial workflow event stream frame")
	}
	return nil
}
