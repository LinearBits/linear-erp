package http

import (
	"bufio"
	"errors"
	"io"
	"net/http"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

// DecodeOptionalJSON decodes the JSON body of an endpoint whose body is
// optional. A request without a body, or with only whitespace, leaves dst at
// its current value; anything else is decoded with the rules of DecodeJSON.
func DecodeOptionalJSON(r *http.Request, dst any) error {
	if r.Body == nil || r.Body == http.NoBody {
		return nil
	}
	limited := http.MaxBytesReader(discardResponseWriter{}, r.Body, MaxRequestBodyBytes)
	body := bufio.NewReader(limited)
	for {
		next, err := body.Peek(1)
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return apperr.BadRequest("invalid JSON payload")
		}
		if !isJSONSpace(next[0]) {
			break
		}
		if _, err := body.Discard(1); err != nil {
			return apperr.BadRequest("invalid JSON payload")
		}
	}
	r.Body = struct {
		io.Reader
		io.Closer
	}{body, limited}
	return DecodeJSON(r, dst)
}

func isJSONSpace(b byte) bool {
	return b == ' ' || b == '\t' || b == '\r' || b == '\n'
}
