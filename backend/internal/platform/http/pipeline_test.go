package http

import (
	"net/http"
	"testing"
)

func TestFlattenStages(t *testing.T) {
	mw1 := Middleware(func(next http.Handler) http.Handler { return next })
	mw2 := Middleware(func(next http.Handler) http.Handler { return next })

	stages := []MiddlewareStage{
		Stage("authentication", mw1),
		Stage("rate_limit"),
		Stage("request_policy", nil, mw2),
	}

	got := FlattenStages(stages...)
	if len(got) != 2 {
		t.Fatalf("FlattenStages len = %d, want 2", len(got))
	}
}
