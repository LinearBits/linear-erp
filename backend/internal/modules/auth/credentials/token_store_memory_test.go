package credentials

import (
	"context"
	"sync"
	"time"
)

// memoryTokenStore is an in-process TokenStore for tests.
type memoryTokenStore struct {
	mu     sync.Mutex
	tokens map[string]memoryToken
}

type memoryToken struct {
	kind      TokenKind
	userID    string
	tenantID  string
	expiresAt time.Time
}

func newMemoryTokenStore() *memoryTokenStore {
	return &memoryTokenStore{tokens: map[string]memoryToken{}}
}

func (st *memoryTokenStore) Issue(_ context.Context, kind TokenKind, userID, tenantID, tokenHash string, expiresAt time.Time) error {
	st.mu.Lock()
	defer st.mu.Unlock()
	for hash, tok := range st.tokens {
		if tok.userID == userID && tok.kind == kind {
			delete(st.tokens, hash)
		}
	}
	st.tokens[tokenHash] = memoryToken{kind: kind, userID: userID, tenantID: tenantID, expiresAt: expiresAt}
	return nil
}

func (st *memoryTokenStore) Consume(_ context.Context, kind TokenKind, tokenHash string) (TokenHolder, bool, error) {
	st.mu.Lock()
	defer st.mu.Unlock()
	tok, found := st.tokens[tokenHash]
	if !found || tok.kind != kind || !time.Now().Before(tok.expiresAt) {
		return TokenHolder{}, false, nil
	}
	delete(st.tokens, tokenHash)
	return TokenHolder{UserID: tok.userID, TenantID: tok.tenantID}, true, nil
}

func (st *memoryTokenStore) Revoke(_ context.Context, kind TokenKind, userID string) error {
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
func (st *memoryTokenStore) count(userID string, kind TokenKind) int {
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

// seed stores token (raw) for the user, expiring at expiresAt.
func (st *memoryTokenStore) seed(kind TokenKind, userID, tenantID, token string, expiresAt time.Time) {
	_ = st.Issue(context.Background(), kind, userID, tenantID, authTokenHash(token), expiresAt)
}
