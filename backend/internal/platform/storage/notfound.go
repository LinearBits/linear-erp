package storage

import (
	"errors"
	"io/fs"

	"github.com/aws/smithy-go"
)

// IsNotFound reports that a Download failed because no object has the key,
// as opposed to the store being unreachable or refusing the read.
func IsNotFound(err error) bool {
	if errors.Is(err, fs.ErrNotExist) {
		return true
	}
	var apiErr smithy.APIError
	if errors.As(err, &apiErr) {
		switch apiErr.ErrorCode() {
		case "NoSuchKey", "NotFound":
			return true
		}
	}
	return false
}
