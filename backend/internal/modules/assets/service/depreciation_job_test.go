package service

import (
	"context"
	"testing"
)

func TestDepreciationJobRejectsMissingDependencies(t *testing.T) {
	for _, job := range []*DepreciationJob{nil, {}} {
		if err := job.RunDaily(context.Background()); err == nil {
			t.Fatal("unconfigured depreciation job reported success")
		}
	}
}
