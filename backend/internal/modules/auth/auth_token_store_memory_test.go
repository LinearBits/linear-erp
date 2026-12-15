package auth

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"sync"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/auth/credentials"
)

// memoryAuthTokenStore is an in-process credentials.TokenStore for root tests
// that drive the credential flows through Services. The credentials
// package has its own copy for its unit tests.
type memoryAuthTokenStore struct {
	mu     sync.Mutex
	tokens map[string]memoryAuthToken
}

type memoryAuthToken struct {
	kind      credentials.TokenKind
	userID    string
	tenantID  string
	expiresAt time.Time
}

func newMemoryAuthTokenStore() *memoryAuthTokenStore {
	return &memoryAuthTokenStore{tokens: map[string]memoryAuthToken{}}
}

func (st *memoryAuthTokenStore) Issue(_ context.Context, kind credentials.TokenKind, userID, tenantID, tokenHash string, expiresAt time.Time) error {
	st.mu.Lock()
	defer st.mu.Unlock()
	for hash, tok := range st.tokens {
		if tok.userID == userID && tok.kind == kind {
			delete(st.tokens, hash)
		}
	}
	st.tokens[tokenHash] = memoryAuthToken{kind: kind, userID: userID, tenantID: tenantID, expiresAt: expiresAt}
	return nil
}

func (st *memoryAuthTokenStore) Consume(_ context.Context, kind credentials.TokenKind, tokenHash string) (credentials.TokenHolder, bool, error) {
	st.mu.Lock()
	defer st.mu.Unlock()
	tok, found := st.tokens[tokenHash]
	if !found || tok.kind != kind || !time.Now().Before(tok.expiresAt) {
		return credentials.TokenHolder{}, false, nil
	}
	delete(st.tokens, tokenHash)
	return credentials.TokenHolder{UserID: tok.userID, TenantID: tok.tenantID}, true, nil
}

func (st *memoryAuthTokenStore) Revoke(_ context.Context, kind credentials.TokenKind, userID string) error {
	st.mu.Lock()
	defer st.mu.Unlock()
	for hash, tok := range st.tokens {
		if tok.userID == userID && tok.kind == kind {
			delete(st.tokens, hash)
		}
	}
	return nil
}

// count reports how many tokens of kind the user holds.
func (st *memoryAuthTokenStore) count(userID string, kind credentials.TokenKind) int {
	st.mu.Lock()
	defer st.mu.Unlock()
	n := 0
	for _, tok := range st.tokens {
		if tok.userID == userID && tok.kind == kind {
			n++
		}
	}
	return n
}

// seed stores token (raw) for the user, expiring at expiresAt. Stored tokens
// are keyed by the hex SHA-256 of the raw token, as the credentials service
// hashes them.
func (st *memoryAuthTokenStore) seed(kind credentials.TokenKind, userID, tenantID, token string, expiresAt time.Time) {
	sum := sha256.Sum256([]byte(token))
	_ = st.Issue(context.Background(), kind, userID, tenantID, hex.EncodeToString(sum[:]), expiresAt)
}
