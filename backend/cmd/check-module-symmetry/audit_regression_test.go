package main

import "testing"

func TestPermissionScannerRecognizesCapabilityCallOnly(t *testing.T) {
	for _, body := range []string{
		`{ if err := plugincaps.CheckEntityPermission(r.Context(), h.auth, key, plugincaps.ActionExport); err != nil { return } }`,
		`{ limits, err := h.auth.CheckPermissionWithLimits(ctx, "sale", "create"); _ = limits; _ = err }`,
	} {
		if !handlerEnforcesAuth(body) {
			t.Errorf("real permission call rejected: %s", body)
		}
	}
	for _, body := range []string{
		`{ /* CheckPermission should happen here */ h.svc.Export() }`,
		`{ message := "CheckPermission"; _ = message }`,
		`{ h.svc.SkipCheckPermission(ctx) }`,
		`{ h.svc.Export() }`,
	} {
		if handlerEnforcesAuth(body) {
			t.Errorf("handler without permission accepted: %s", body)
		}
	}
}
