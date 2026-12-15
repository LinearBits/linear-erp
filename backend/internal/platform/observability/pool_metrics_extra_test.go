package observability

import (
	"testing"
	"time"
)

func TestRecordPoolAcquire(t *testing.T) {
	RecordPoolAcquire(time.Millisecond)
}
