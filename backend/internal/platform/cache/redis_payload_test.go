package cache

import (
	"bytes"
	"compress/gzip"
	"encoding/binary"
	"strings"
	"testing"
)

func TestEncodeDecodeRedisPayload_smallPayloadUncompressed(t *testing.T) {
	in := []byte(`{"items":[{"id":"1"}]}`)
	out, err := encodeRedisPayload(in)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(out, in) {
		t.Fatalf("small payload should remain uncompressed")
	}
	decoded, err := decodeRedisPayload(out)
	if err != nil || !bytes.Equal(decoded, in) {
		t.Fatalf("round trip failed: %v decoded=%q", err, decoded)
	}
}

func TestEncodeDecodeRedisPayload_largePayloadCompressed(t *testing.T) {
	in := bytes.Repeat([]byte("x"), redisCompressionThreshold+64)
	encoded, err := encodeRedisPayload(in)
	if err != nil {
		t.Fatal(err)
	}
	if len(encoded) >= len(in) {
		t.Fatalf("expected compressed payload to shrink, got %d vs %d", len(encoded), len(in))
	}
	decoded, err := decodeRedisPayload(encoded)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(decoded, in) {
		t.Fatal("decompressed payload mismatch")
	}
}

func TestDecodeRedisPayload_rejectsOversizedGzipBomb(t *testing.T) {
	var buf bytes.Buffer
	if err := binary.Write(&buf, binary.BigEndian, redisCompressionMagic); err != nil {
		t.Fatal(err)
	}
	gw := gzip.NewWriter(&buf)
	chunk := bytes.Repeat([]byte("A"), 64*1024)
	for written := 0; written <= maxRedisDecompressedBytes; written += len(chunk) {
		if _, err := gw.Write(chunk); err != nil {
			t.Fatal(err)
		}
	}
	if err := gw.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := decodeRedisPayload(buf.Bytes()); err == nil || !strings.Contains(err.Error(), "exceeds") {
		t.Fatalf("expected oversized payload error, got %v", err)
	}
}
