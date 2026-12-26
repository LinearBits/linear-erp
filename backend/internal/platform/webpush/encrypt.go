package webpush

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
)

const (
	recordSize    = 4096
	maxPayloadLen = 3800 // leaves ample room for delimiter and 16-byte GCM tag inside 4096-byte record
)

// Encrypt encrypts plaintext according to RFC 8291 (aes128gcm content encoding)
// using the browser subscription's P-256 public key (p256dh) and auth secret.
func Encrypt(plaintext []byte, p256dhB64, authB64 string) ([]byte, error) {
	if len(plaintext) > maxPayloadLen {
		return nil, fmt.Errorf("webpush: payload exceeds %d bytes", maxPayloadLen)
	}
	uaPubBytes, err := decodeB64URL(p256dhB64)
	if err != nil || len(uaPubBytes) != 65 || uaPubBytes[0] != 0x04 {
		return nil, errors.New("webpush: invalid p256dh subscription key")
	}
	authSecret, err := decodeB64URL(authB64)
	if err != nil || len(authSecret) < 16 {
		return nil, errors.New("webpush: invalid auth subscription secret")
	}
	asPriv, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		return nil, fmt.Errorf("webpush: generate ephemeral key: %w", err)
	}
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return nil, fmt.Errorf("webpush: generate salt: %w", err)
	}
	return encryptWithKeys(plaintext, uaPubBytes, authSecret, asPriv, salt)
}

func encryptWithKeys(plaintext, uaPubBytes, authSecret []byte, asPriv *ecdh.PrivateKey, salt []byte) ([]byte, error) {
	uaPub, err := ecdh.P256().NewPublicKey(uaPubBytes)
	if err != nil {
		return nil, fmt.Errorf("webpush: parse p256dh key: %w", err)
	}
	ecdhSecret, err := asPriv.ECDH(uaPub)
	if err != nil {
		return nil, fmt.Errorf("webpush: derive shared secret: %w", err)
	}
	asPubBytes := asPriv.PublicKey().Bytes()

	// RFC 8291 section 3.4: derive IKM using auth secret and key info.
	keyInfo := make([]byte, 0, len("WebPush: info\x00")+len(uaPubBytes)+len(asPubBytes))
	keyInfo = append(keyInfo, "WebPush: info\x00"...)
	keyInfo = append(keyInfo, uaPubBytes...)
	keyInfo = append(keyInfo, asPubBytes...)
	ikm, err := hkdf.Key(sha256.New, ecdhSecret, authSecret, string(keyInfo), 32)
	if err != nil {
		return nil, fmt.Errorf("webpush: derive ikm: %w", err)
	}

	// RFC 8188 section 2.2-2.3: derive CEK (16 bytes) and nonce (12 bytes).
	cek, err := hkdf.Key(sha256.New, ikm, salt, "Content-Encoding: aes128gcm\x00", 16)
	if err != nil {
		return nil, fmt.Errorf("webpush: derive cek: %w", err)
	}
	nonce, err := hkdf.Key(sha256.New, ikm, salt, "Content-Encoding: nonce\x00", 12)
	if err != nil {
		return nil, fmt.Errorf("webpush: derive nonce: %w", err)
	}

	block, err := aes.NewCipher(cek)
	if err != nil {
		return nil, fmt.Errorf("webpush: create cipher: %w", err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("webpush: create gcm: %w", err)
	}

	// Single final record: plaintext || 0x02 delimiter.
	padded := make([]byte, len(plaintext)+1)
	copy(padded, plaintext)
	padded[len(plaintext)] = 0x02
	ciphertext := gcm.Seal(nil, nonce, padded, nil)

	// RFC 8188 header: salt (16) || rs (4 BE) || idlen (1) || asPub (65).
	header := make([]byte, 0, 16+4+1+len(asPubBytes)+len(ciphertext))
	header = append(header, salt...)
	header = binary.BigEndian.AppendUint32(header, recordSize)
	header = append(header, byte(len(asPubBytes)))
	header = append(header, asPubBytes...)
	header = append(header, ciphertext...)
	return header, nil
}

func decodeB64URL(s string) ([]byte, error) {
	if b, err := base64.RawURLEncoding.DecodeString(s); err == nil {
		return b, nil
	}
	return base64.URLEncoding.DecodeString(s)
}
