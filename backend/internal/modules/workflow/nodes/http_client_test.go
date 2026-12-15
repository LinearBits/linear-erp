package nodes

import (
	"net/http"
	"testing"
)

func TestHTTPClientFrom(t *testing.T) {
	if HTTPClientFrom(NodeContext{}) != DefaultHTTPClient {
		t.Fatal("missing env should use the default client")
	}
	custom := &http.Client{}
	got := HTTPClientFrom(NodeContext{Env: Env{HTTP: custom}})
	if got != custom {
		t.Fatal("env client should be used when set")
	}
}
