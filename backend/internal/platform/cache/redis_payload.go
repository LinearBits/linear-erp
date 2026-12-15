package cache

import (
	"bytes"
	"compress/gzip"
	"encoding/binary"
	"fmt"
	"io"
)

const (
	// redisCompressionThreshold is the minimum payload size before gzip is applied.
	redisCompressionThreshold = 1024
	// redisCompressionMagic prefixes gzip-compressed Redis values.
	redisCompressionMagic uint32 = 0x1f8b0800 // gzip header sentinel (distinct from raw JSON)
	// maxRedisDecompressedBytes bounds gzip inflation to guard against corrupt/bomb payloads.
	maxRedisDecompressedBytes = 16 << 20 // 16 MiB
)

// encodeRedisPayload gzip-compresses data when it exceeds the threshold.
func encodeRedisPayload(data []byte) ([]byte, error) {
	if len(data) < redisCompressionThreshold {
		return data, nil
	}
	var buf bytes.Buffer
	if err := binary.Write(&buf, binary.BigEndian, redisCompressionMagic); err != nil {
		return nil, fmt.Errorf("write compression magic: %w", err)
	}
	gw := gzip.NewWriter(&buf)
	if _, err := gw.Write(data); err != nil {
		_ = gw.Close()
		return nil, fmt.Errorf("gzip compress: %w", err)
	}
	if err := gw.Close(); err != nil {
		return nil, fmt.Errorf("gzip close: %w", err)
	}
	return buf.Bytes(), nil
}

// decodeRedisPayload reverses encodeRedisPayload. Uncompressed payloads pass through.
func decodeRedisPayload(data []byte) ([]byte, error) {
	if len(data) < 4 {
		return data, nil
	}
	if binary.BigEndian.Uint32(data[:4]) != redisCompressionMagic {
		return data, nil
	}
	gr, err := gzip.NewReader(bytes.NewReader(data[4:]))
	if err != nil {
		return nil, fmt.Errorf("gzip reader: %w", err)
	}
	defer gr.Close()
	out, err := io.ReadAll(io.LimitReader(gr, maxRedisDecompressedBytes+1))
	if err != nil {
		return nil, fmt.Errorf("gzip decompress: %w", err)
	}
	if len(out) > maxRedisDecompressedBytes {
		return nil, fmt.Errorf("gzip decompress exceeds %d byte limit", maxRedisDecompressedBytes)
	}
	return out, nil
}
