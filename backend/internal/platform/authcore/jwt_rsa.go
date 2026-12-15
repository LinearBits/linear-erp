package authcore

import (
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

var (
	errInvalidJWTPrivateKey = errors.New("jwt: invalid RSA private key PEM")
	errInvalidJWTPublicKey  = errors.New("jwt: invalid RSA public key PEM")
)

type rsaKeyMaterial struct {
	id         string
	privateKey *rsa.PrivateKey
	publicKey  *rsa.PublicKey
}

// RS256Key holds an RSA key pair for JWT signing and verification.
type RS256Key struct {
	ID         string
	PrivatePEM string
	PublicPEM  string
}

// ParseRSAPrivateKeyPEM decodes a PKCS#1 or PKCS#8 PEM private key.
func ParseRSAPrivateKeyPEM(pemData string) (*rsa.PrivateKey, error) {
	block, _ := pem.Decode([]byte(strings.TrimSpace(pemData)))
	if block == nil {
		logging.LogInfraWarning(logging.RootContext("platform", "auth"), "auth.jwt_rsa.private_key_pem_invalid", "auth.ParseRSAPrivateKeyPEM", "decode_pem", errInvalidJWTPrivateKey)
		return nil, errInvalidJWTPrivateKey
	}
	switch block.Type {
	case "RSA PRIVATE KEY":
		key, err := x509.ParsePKCS1PrivateKey(block.Bytes)
		if err != nil {
			logging.LogInfraWarning(logging.RootContext("platform", "auth"), "auth.jwt_rsa.private_key_parse_failed", "auth.ParseRSAPrivateKeyPEM", "parse_pkcs1", err)
			return nil, err
		}
		return key, nil
	case "PRIVATE KEY":
		key, err := x509.ParsePKCS8PrivateKey(block.Bytes)
		if err != nil {
			logging.LogInfraWarning(logging.RootContext("platform", "auth"), "auth.jwt_rsa.private_key_parse_failed", "auth.ParseRSAPrivateKeyPEM", "parse_pkcs8", err)
			return nil, fmt.Errorf("%w: %v", errInvalidJWTPrivateKey, err)
		}
		rsaKey, ok := key.(*rsa.PrivateKey)
		if !ok {
			logging.LogInfraWarning(logging.RootContext("platform", "auth"), "auth.jwt_rsa.private_key_type_invalid", "auth.ParseRSAPrivateKeyPEM", "assert_rsa_private_key", errInvalidJWTPrivateKey)
			return nil, errInvalidJWTPrivateKey
		}
		return rsaKey, nil
	default:
		logging.InfraEvent(
			logging.RootContext("platform", "auth"), slog.LevelWarn, "auth.jwt_rsa.private_key_pem_invalid",
			logging.ErrorAttr(errInvalidJWTPrivateKey),
			slog.String("pem_type", block.Type),
			slog.String(logging.FieldFailureLocation, "auth.ParseRSAPrivateKeyPEM"),
			slog.String(logging.FieldFailureStep, "validate_pem_type"),
		)
		return nil, errInvalidJWTPrivateKey
	}
}

// ParseRSAPublicKeyPEM decodes a PKIX PEM public key.
func ParseRSAPublicKeyPEM(pemData string) (*rsa.PublicKey, error) {
	block, _ := pem.Decode([]byte(strings.TrimSpace(pemData)))
	if block == nil {
		logging.LogInfraWarning(logging.RootContext("platform", "auth"), "auth.jwt_rsa.public_key_pem_invalid", "auth.ParseRSAPublicKeyPEM", "decode_pem", errInvalidJWTPublicKey)
		return nil, errInvalidJWTPublicKey
	}
	pub, err := x509.ParsePKIXPublicKey(block.Bytes)
	if err != nil {
		logging.LogInfraWarning(logging.RootContext("platform", "auth"), "auth.jwt_rsa.public_key_parse_failed", "auth.ParseRSAPublicKeyPEM", "parse_pkix", err)
		return nil, fmt.Errorf("%w: %v", errInvalidJWTPublicKey, err)
	}
	rsaPub, ok := pub.(*rsa.PublicKey)
	if !ok {
		logging.LogInfraWarning(logging.RootContext("platform", "auth"), "auth.jwt_rsa.public_key_type_invalid", "auth.ParseRSAPublicKeyPEM", "assert_rsa_public_key", errInvalidJWTPublicKey)
		return nil, errInvalidJWTPublicKey
	}
	return rsaPub, nil
}

// NewJWTManagerRS256Ring builds a JWTManager that signs with RS256.
func NewJWTManagerRS256Ring(
	keys []RS256Key,
	signingIndex int,
	expiry time.Duration,
	store RevocationStore,
) (*JWTManager, error) {
	if len(keys) == 0 {
		err := fmt.Errorf("jwt: at least one RS256 key is required")
		logging.LogInfraWarning(logging.RootContext("platform", "auth"), "auth.jwt_rsa.keys_required", "auth.NewJWTManagerRS256Ring", "validate_keys", err)
		return nil, err
	}
	if signingIndex < 0 || signingIndex >= len(keys) {
		err := fmt.Errorf("jwt: signing index out of range")
		logging.InfraEvent(
			logging.RootContext("platform", "auth"), slog.LevelWarn, "auth.jwt_rsa.signing_index_invalid",
			logging.ErrorAttr(err),
			slog.Int("signing_index", signingIndex),
			slog.Int("key_count", len(keys)),
			slog.String(logging.FieldFailureLocation, "auth.NewJWTManagerRS256Ring"),
			slog.String(logging.FieldFailureStep, "validate_signing_index"),
		)
		return nil, err
	}
	mat := make([]rsaKeyMaterial, 0, len(keys))
	ids := make(map[string]struct{})
	filteredSigningIdx := -1
	for origIdx, k := range keys {
		if strings.TrimSpace(k.PrivatePEM) == "" || strings.TrimSpace(k.PublicPEM) == "" {
			continue
		}
		priv, err := ParseRSAPrivateKeyPEM(k.PrivatePEM)
		if err != nil {
			logging.InfraEvent(
				logging.RootContext("platform", "auth"), slog.LevelWarn, "auth.jwt_rsa.private_key_invalid",
				logging.ErrorAttr(err),
				slog.Int("key_index", origIdx),
				slog.String(logging.FieldFailureLocation, "auth.NewJWTManagerRS256Ring"),
				slog.String(logging.FieldFailureStep, "parse_private_key"),
			)
			return nil, err
		}
		pub, err := ParseRSAPublicKeyPEM(k.PublicPEM)
		if err != nil {
			logging.InfraEvent(
				logging.RootContext("platform", "auth"), slog.LevelWarn, "auth.jwt_rsa.public_key_invalid",
				logging.ErrorAttr(err),
				slog.Int("key_index", origIdx),
				slog.String(logging.FieldFailureLocation, "auth.NewJWTManagerRS256Ring"),
				slog.String(logging.FieldFailureStep, "parse_public_key"),
			)
			return nil, err
		}
		id := strings.TrimSpace(k.ID)
		if id == "" {
			err := fmt.Errorf("jwt: RS256 key at index %d has no key id", origIdx)
			logging.LogInfraWarning(logging.RootContext("platform", "auth"), "auth.jwt_rsa.key_id_missing", "auth.NewJWTManagerRS256Ring", "validate_key_id", err)
			return nil, err
		}
		if _, dup := ids[id]; dup {
			err := fmt.Errorf("jwt: duplicate key id %q", id)
			logging.InfraEvent(
				logging.RootContext("platform", "auth"), slog.LevelWarn, "auth.jwt_rsa.key_id_duplicate",
				logging.ErrorAttr(err),
				slog.String("key_id", id),
				slog.String(logging.FieldFailureLocation, "auth.NewJWTManagerRS256Ring"),
				slog.String(logging.FieldFailureStep, "validate_key_id"),
			)
			return nil, err
		}
		ids[id] = struct{}{}
		if origIdx == signingIndex {
			filteredSigningIdx = len(mat)
		}
		mat = append(mat, rsaKeyMaterial{id: id, privateKey: priv, publicKey: pub})
	}
	if len(mat) == 0 {
		err := fmt.Errorf("jwt: no valid RS256 keys")
		logging.LogInfraWarning(logging.RootContext("platform", "auth"), "auth.jwt_rsa.no_valid_keys", "auth.NewJWTManagerRS256Ring", "validate_filtered_keys", err)
		return nil, err
	}
	if filteredSigningIdx < 0 {
		err := fmt.Errorf("jwt: signing key at index %d is invalid", signingIndex)
		logging.InfraEvent(
			logging.RootContext("platform", "auth"), slog.LevelWarn, "auth.jwt_rsa.signing_key_invalid",
			logging.ErrorAttr(err),
			slog.Int("signing_index", signingIndex),
			slog.String(logging.FieldFailureLocation, "auth.NewJWTManagerRS256Ring"),
			slog.String(logging.FieldFailureStep, "validate_filtered_signing_key"),
		)
		return nil, err
	}
	sign := mat[filteredSigningIdx]
	return &JWTManager{
		rsaKeys:        mat,
		signingRSAIdx:  filteredSigningIdx,
		signingKeyID:   sign.id,
		signingMethod:  jwt.SigningMethodRS256,
		expiry:         expiry,
		revokeStore:    store,
		userEpochStore: resolveUserEpochStore(store),
	}, nil
}

func (m *JWTManager) rsaKeyFunc(t *jwt.Token) (any, error) {
	if _, ok := t.Method.(*jwt.SigningMethodRSA); !ok {
		return nil, ErrInvalidToken
	}
	kid, _ := t.Header["kid"].(string)
	if kid == "" {
		return nil, ErrInvalidToken
	}
	for _, k := range m.rsaKeys {
		if k.id == kid {
			return k.publicKey, nil
		}
	}
	return nil, ErrInvalidToken
}
