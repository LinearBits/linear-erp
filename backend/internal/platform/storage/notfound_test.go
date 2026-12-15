package storage

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/aws/smithy-go"
)

func TestIsNotFound(t *testing.T) {
	local := NewLocalStorage(t.TempDir())
	_, err := local.Download(context.Background(), "t/c/none.pdf")
	if !IsNotFound(err) {
		t.Errorf("a missing local file: %v", err)
	}
	if !IsNotFound(fmt.Errorf("s3 get object: %w", &smithy.GenericAPIError{Code: "NoSuchKey", Message: "gone"})) {
		t.Error("an S3 object that does not exist was not recognised")
	}
	for _, other := range []error{
		nil,
		errors.New("connection refused"),
		fmt.Errorf("s3 get object: %w", &smithy.GenericAPIError{Code: "AccessDenied", Message: "no"}),
	} {
		if IsNotFound(other) {
			t.Errorf("%v was taken for a missing file", other)
		}
	}
}
