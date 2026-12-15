package app

import (
	"context"
	"strings"
	"testing"

	platformcfg "github.com/LinearBits/linear-erp/internal/platform/config"
)

func TestBuildRedisClient_EmptyURLOptional(t *testing.T) {
	rdb, cb, err := buildRedisClient(context.Background(), platformcfg.Config{})
	if err != nil {
		t.Fatalf("empty REDIS_URL must skip Redis: %v", err)
	}
	if rdb != nil || cb != nil {
		t.Fatal("expected nil client when REDIS_URL is empty")
	}
}

func TestBuildRedisClient_EmptyURLRequired(t *testing.T) {
	_, _, err := buildRedisClient(context.Background(), platformcfg.Config{RedisRequired: true})
	if err == nil {
		t.Fatal("expected error when Redis is required and REDIS_URL is empty")
	}
}

func TestBuildRedisClient_InvalidURLFailsClosed(t *testing.T) {
	_, _, err := buildRedisClient(context.Background(), platformcfg.Config{
		RedisURL: "not-a-redis-url",
	})
	if err == nil {
		t.Fatal("configured invalid REDIS_URL must fail closed")
	}
	if !strings.Contains(err.Error(), "parse REDIS_URL") {
		t.Fatalf("got %v", err)
	}
}
