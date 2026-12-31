package personaldata

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestFileKeyNamesOnlyFilesOfTheWorkspace(t *testing.T) {
	const shop = "0D7484A1-a608-550a-8a6a-3c76e8ee37f9"
	key := "0d7484a1-a608-550a-8a6a-3c76e8ee37f9/customers/photo.png"
	for address, want := range map[string]string{
		"/api/v1/public/files/" + key:                           key,
		"https://shop.test/api/v1/public/files/" + key + "?v=2": key,
		"":                                "",
		"https://pictures.test/photo.png": "",
		"/api/v1/public/files/11111111-1111-1111-1111-111111111111/photo.png":                                  "",
		"/api/v1/public/files/0d7484a1-a608-550a-8a6a-3c76e8ee37f9/../11111111-1111-1111-1111-111111111111/a":  "",
		"/api/v1/public/files/0d7484a1-a608-550a-8a6a-3c76e8ee37f9/%2e%2e/11111111-1111-1111-1111-111111111/a": "",
		"://": "",
	} {
		require.Equal(t, want, fileKey(shop, address), address)
	}
}

func TestZipAttachmentName_DisambiguatesDuplicates(t *testing.T) {
	used := map[string]bool{}
	a := zipAttachmentName("t1/customers/photo.png", used)
	b := zipAttachmentName("t1/orders/photo.png", used)
	c := zipAttachmentName("t1/invoices/photo.png", used)
	require.Equal(t, "files/photo.png", a)
	require.NotEqual(t, a, b)
	require.NotEqual(t, a, c)
	require.NotEqual(t, b, c)
	require.True(t, len(b) > len("files/photo.png"))
}
