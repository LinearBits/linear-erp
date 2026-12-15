package service

import "testing"

// TestCheckRegisterDevices: the Devices editor's printer, drawer and display
// settings are checked before a register saves them.
func TestCheckRegisterDevices(t *testing.T) {
	for _, tc := range []struct {
		name string
		data map[string]any
		ok   bool
	}{
		{"network printer", map[string]any{"receipt_printer_settings": map[string]any{"printer_type": "thermal", "connection_type": "network", "ip_address": "192.168.1.40", "port": 9100.0}}, true},
		{"network printer by host name", map[string]any{"receipt_printer_settings": `{"connection_type":"network","ip_address":"printer-1.local"}`}, true},
		{"network printer without address", map[string]any{"receipt_printer_settings": map[string]any{"connection_type": "network"}}, false},
		{"bad port", map[string]any{"receipt_printer_settings": map[string]any{"connection_type": "usb", "port": 70000.0}}, false},
		{"unknown printer type", map[string]any{"receipt_printer_settings": map[string]any{"printer_type": "laser"}}, false},
		{"drawer switches", map[string]any{"cash_drawer_settings": map[string]any{"enabled": true, "auto_open_on_cash_sale": false}}, true},
		{"drawer switch as text", map[string]any{"cash_drawer_settings": map[string]any{"enabled": "yes"}}, false},
		{"unknown drawer key", map[string]any{"cash_drawer_settings": map[string]any{"open_command": "x"}}, false},
		{"display url", map[string]any{"customer_display_settings": map[string]any{"enabled": true, "display_url": "https://display.local/pos"}}, true},
		{"display url not http", map[string]any{"customer_display_settings": map[string]any{"display_url": "javascript:alert(1)"}}, false},
		{"not an object", map[string]any{"cash_drawer_settings": "[1]"}, false},
	} {
		if err := checkRegisterDevices(tc.data); (err == nil) != tc.ok {
			t.Errorf("%s: err = %v, want ok %v", tc.name, err, tc.ok)
		}
	}
}
