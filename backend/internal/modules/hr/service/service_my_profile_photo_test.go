package service

import "testing"

func TestCheckPhotoURLAcceptsBuiltInImages(t *testing.T) {
	for _, ok := range []string{"default:avatar/person-03", "default:role/cashier", "/api/v1/files/x.webp", "icon:User"} {
		if err := checkPhotoURL(ok); err != nil {
			t.Errorf("checkPhotoURL(%q) = %v", ok, err)
		}
	}
	for _, bad := range []string{"default:nope/x", "default:avatar/../x", "javascript:alert(1)"} {
		if err := checkPhotoURL(bad); err == nil {
			t.Errorf("checkPhotoURL(%q) accepted", bad)
		}
	}
}
