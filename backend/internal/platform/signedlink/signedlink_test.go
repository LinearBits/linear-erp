package signedlink

import (
	"net/url"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/LinearBits/linear-erp/internal/platform/config"
)

func TestSignerOpensOnlyWhatItSigned(t *testing.T) {
	now := time.Date(2026, 12, 23, 10, 0, 0, 0, time.UTC)
	cfg := config.Config{JWTSecret: "session-key-for-tests"}
	signer := New(cfg, "copies")
	require.True(t, signer.Ready())
	query, err := url.ParseQuery(signer.Query("shop/request", now.Add(Lifetime)))
	require.NoError(t, err)
	expires, sig := query.Get("expires"), query.Get("sig")

	require.True(t, signer.Valid("shop/request", expires, sig, now))
	require.False(t, signer.Valid("other/request", expires, sig, now), "another subject")
	require.False(t, signer.Valid("shop/request", expires, sig, now.Add(Lifetime+time.Second)), "too late")
	require.False(t, signer.Valid("shop/request", "9999999999", sig, now), "a longer life than it was signed for")
	require.False(t, signer.Valid("shop/request", "soon", sig, now))
	require.False(t, New(cfg, "exports").Valid("shop/request", expires, sig, now), "a link for another kind of download")

	other := New(config.Config{JWTSecret: "session-key-for-tests", FilesSigningKey: "files-key-for-tests"}, "copies")
	require.False(t, other.Valid("shop/request", expires, sig, now), "the files key wins over the session key")
	require.False(t, New(config.Config{}, "copies").Ready())
	require.False(t, New(config.Config{}, "copies").Valid("shop/request", expires, sig, now), "a server without a key opens nothing")
}
