package possettings

import (
	"fmt"
	"net"
	"slices"
	"strconv"
	"strings"
)

// Settings of a till that serves tables: the printer of each kitchen station
// and the service charge. All of them are off until the company sets them.
const (
	keyKitchenPrinterPrefix = "kitchen_printer_"
	KeyKitchenPaperNarrow   = "kitchen_paper_narrow"

	KeyServiceChargePct      = "service_charge_pct"
	KeyServiceChargeTaxed    = "service_charge_taxed"
	KeyServiceChargeDineIn   = "service_charge_dine_in"
	KeyServiceChargeTakeaway = "service_charge_takeaway"
	KeyServiceChargeDelivery = "service_charge_delivery"
)

// KitchenStations are the stations a kitchen ticket is fired to.
var KitchenStations = [4]string{"kitchen", "grill", "bar", "pastry"}

// KitchenPrinters are the stations' printers, in the order of KitchenStations;
// "" for a station that has none.
type KitchenPrinters [len(KitchenStations)]string

// ByStation names the stations that have a printer.
func (p KitchenPrinters) ByStation() map[string]string {
	out := map[string]string{}
	for i, station := range KitchenStations {
		if p[i] != "" {
			out[station] = p[i]
		}
	}
	return out
}

// KitchenPrinterTill prints a station's tickets on the printer connected to
// the till that fired them.
const KitchenPrinterTill = "till"

// Kitchen printers listen on the ports a shop printer may use (printToShopPrinter).
const (
	kitchenPrinterFirstPort = 9100
	kitchenPrinterLastPort  = 9109
	maxPrinterAddress       = 120
)

// How an order leaves the kitchen.
const (
	OrderDineIn   = "dine_in"
	OrderTakeaway = "takeaway"
	OrderDelivery = "delivery"
)

// OrderType reads an order type; "" is an order without one. ok is false for
// anything else.
func OrderType(raw string) (orderType string, ok bool) {
	orderType = strings.ToLower(strings.TrimSpace(raw))
	switch orderType {
	case "", OrderDineIn, OrderTakeaway, OrderDelivery:
		return orderType, true
	}
	return "", false
}

// ServiceCharge is what the company adds to an order of the chosen types: Pct
// of the goods after discounts, taxed like a standard-rated product when Taxed.
type ServiceCharge struct {
	Pct                        float64
	Taxed                      bool
	DineIn, Takeaway, Delivery bool
}

// AppliesTo reports whether an order of this type carries the charge. An
// order without a type never does: a counter sale and an API caller that
// names none are charged as before.
func (c ServiceCharge) AppliesTo(orderType string) bool {
	if c.Pct <= 0 {
		return false
	}
	switch orderType {
	case OrderDineIn:
		return c.DineIn
	case OrderTakeaway:
		return c.Takeaway
	case OrderDelivery:
		return c.Delivery
	}
	return false
}

// OrderTypes are the order types that carry the charge.
func (c ServiceCharge) OrderTypes() []string {
	out := []string{}
	for _, orderType := range []string{OrderDineIn, OrderTakeaway, OrderDelivery} {
		if c.AppliesTo(orderType) {
			out = append(out, orderType)
		}
	}
	return out
}

func kitchenStationOf(key string) (index int, ok bool) {
	name, ok := strings.CutPrefix(key, keyKitchenPrinterPrefix)
	if !ok {
		return 0, false
	}
	index = slices.Index(KitchenStations[:], name)
	return index, index >= 0
}

// kitchenPrinter reads a station's printer: "" for none, KitchenPrinterTill,
// or the address of a printer on the shop's network, with :port when it is
// not 9100.
func kitchenPrinter(value any) (string, error) {
	text, ok := value.(string)
	if !ok {
		return "", fmt.Errorf("enter the printer's address, such as 192.168.1.50")
	}
	text = strings.TrimSpace(text)
	if text == "" || strings.EqualFold(text, KitchenPrinterTill) {
		return strings.ToLower(text), nil
	}
	if len(text) > maxPrinterAddress || strings.ContainsAny(text, " \t\r\n/\\@?#[]") {
		return "", fmt.Errorf("enter only the printer's address, such as 192.168.1.50")
	}
	if !strings.Contains(text, ":") {
		return text, nil
	}
	host, port, err := net.SplitHostPort(text)
	if err != nil || host == "" {
		return "", fmt.Errorf("enter the printer's address, such as 192.168.1.50:9100")
	}
	if n, err := strconv.Atoi(port); err != nil || n < kitchenPrinterFirstPort || n > kitchenPrinterLastPort {
		return "", fmt.Errorf("a printer's port is between %d and %d; most use %d", kitchenPrinterFirstPort, kitchenPrinterLastPort, kitchenPrinterFirstPort)
	}
	return text, nil
}

// applyHospitality reads a saved row of these settings; false for any other key.
func (s *Settings) applyHospitality(key string, value any) bool {
	if station, ok := kitchenStationOf(key); ok {
		if printer, err := kitchenPrinter(value); err == nil {
			s.KitchenPrinters[station] = printer
		}
		return true
	}
	if key == KeyServiceChargePct {
		if n, ok := Amount(value); ok && n <= 100 {
			s.ServiceCharge.Pct = n
		}
		return true
	}
	if field := s.hospitalitySwitch(key); field != nil {
		if b, ok := value.(bool); ok {
			*field = b
		}
		return true
	}
	return false
}

func (s *Settings) hospitalitySwitch(key string) *bool {
	switch key {
	case KeyKitchenPaperNarrow:
		return &s.KitchenPaperNarrow
	case KeyServiceChargeTaxed:
		return &s.ServiceCharge.Taxed
	case KeyServiceChargeDineIn:
		return &s.ServiceCharge.DineIn
	case KeyServiceChargeTakeaway:
		return &s.ServiceCharge.Takeaway
	case KeyServiceChargeDelivery:
		return &s.ServiceCharge.Delivery
	}
	return nil
}

// validateHospitality checks a row of these settings; known is false for any
// other key.
func validateHospitality(key string, value any) (known bool, err error) {
	if _, ok := kitchenStationOf(key); ok {
		if _, err := kitchenPrinter(value); err != nil {
			return true, fmt.Errorf("%s: %w", key, err)
		}
		return true, nil
	}
	if key == KeyServiceChargePct {
		if n, ok := Amount(value); !ok || n > 100 {
			return true, fmt.Errorf("%s must be a percentage from 0 to 100", key)
		}
		return true, nil
	}
	if (&Settings{}).hospitalitySwitch(key) != nil {
		if _, ok := value.(bool); !ok {
			return true, fmt.Errorf("%s must be true or false", key)
		}
		return true, nil
	}
	return false, nil
}
