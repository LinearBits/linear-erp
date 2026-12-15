package service

import (
	"fmt"
	"net"
	"net/url"
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

// A register's devices, edited in its Terminal Settings sheet (Devices) and
// read by the till: the receipt printer (checkoutReceiptUtils, HardwareManager),
// the cash drawer (checkoutPostSaleCleanup) and the customer display
// (usePosTerminalCustomerDisplayCluster).
var registerDeviceFields = map[string]func(map[string]any) error{
	"receipt_printer_settings":  validateReceiptPrinterSettings,
	"cash_drawer_settings":      validateCashDrawerSettings,
	"customer_display_settings": validateCustomerDisplaySettings,
}

var (
	printerTypes       = map[string]bool{"none": true, "thermal": true, "a4": true}
	printerConnections = map[string]bool{"browser": true, "usb": true, "network": true, "bluetooth": true}
)

// checkRegisterDevices refuses device settings the till cannot use. A field
// that is not an object, or names a key the till does not read, is refused.
func checkRegisterDevices(data map[string]any) error {
	for field, check := range registerDeviceFields {
		raw, ok := data[field]
		if !ok || raw == nil {
			continue
		}
		obj, err := deviceObject(raw)
		if err != nil {
			return apperr.Validation(field + " must be an object")
		}
		if err := check(obj); err != nil {
			return apperr.Validation(field + ": " + err.Error())
		}
		data[field] = obj
	}
	return nil
}

func deviceObject(raw any) (map[string]any, error) {
	out, err := conv.JSONObject(raw)
	if err != nil || out == nil {
		return nil, fmt.Errorf("not an object")
	}
	return out, nil
}

func onlyKeys(obj map[string]any, keys ...string) error {
	allowed := map[string]bool{}
	for _, k := range keys {
		allowed[k] = true
	}
	for k := range obj {
		if !allowed[k] {
			return fmt.Errorf("%q is not a setting of this device", k)
		}
	}
	return nil
}

func boolKeys(obj map[string]any, keys ...string) error {
	for _, k := range keys {
		if v, ok := obj[k]; ok {
			if _, isBool := v.(bool); !isBool {
				return fmt.Errorf("%s must be true or false", k)
			}
		}
	}
	return nil
}

func validateReceiptPrinterSettings(obj map[string]any) error {
	if err := onlyKeys(obj, "printer_type", "connection_type", "ip_address", "port"); err != nil {
		return err
	}
	if v, ok := obj["printer_type"]; ok && !printerTypes[conv.AsString(v)] {
		return fmt.Errorf("printer_type must be none, thermal or a4")
	}
	connection := conv.AsString(obj["connection_type"])
	if _, ok := obj["connection_type"]; ok && !printerConnections[connection] {
		return fmt.Errorf("connection_type must be browser, usb, network or bluetooth")
	}
	if connection == "network" {
		host := strings.TrimSpace(conv.AsString(obj["ip_address"]))
		if host == "" || (net.ParseIP(host) == nil && !validHostname(host)) {
			return fmt.Errorf("a network printer needs its IP address or host name")
		}
		obj["ip_address"] = host
	}
	if v, ok := obj["port"]; ok && v != nil {
		port, isNum := conv.AsFloat64(v)
		if !isNum || port != float64(int(port)) || port < 1 || port > 65535 {
			return fmt.Errorf("port must be a whole number from 1 to 65535")
		}
	}
	return nil
}

func validHostname(host string) bool {
	if len(host) > 253 {
		return false
	}
	for _, label := range strings.Split(host, ".") {
		if label == "" || len(label) > 63 {
			return false
		}
		for _, r := range label {
			if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-') {
				return false
			}
		}
	}
	return true
}

func validateCashDrawerSettings(obj map[string]any) error {
	if err := onlyKeys(obj, "enabled", "auto_open_on_cash_sale"); err != nil {
		return err
	}
	return boolKeys(obj, "enabled", "auto_open_on_cash_sale")
}

func validateCustomerDisplaySettings(obj map[string]any) error {
	if err := onlyKeys(obj, "enabled", "display_url"); err != nil {
		return err
	}
	if err := boolKeys(obj, "enabled"); err != nil {
		return err
	}
	if raw := strings.TrimSpace(conv.AsString(obj["display_url"])); raw != "" {
		u, err := url.Parse(raw)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			return fmt.Errorf("display_url must be an http or https address")
		}
		obj["display_url"] = raw
	}
	return nil
}
