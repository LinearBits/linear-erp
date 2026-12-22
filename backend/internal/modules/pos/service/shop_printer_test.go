package service

import (
	"context"
	"errors"
	"io"
	"net"
	"testing"

	"github.com/LinearBits/linear-erp/internal/pkg/apperr"
)

func printerFor(t *testing.T, enabled bool, names map[string]string) (*shopPrinter, *[]string, chan []byte) {
	t.Helper()
	dialled := &[]string{}
	printed := make(chan []byte, 1)
	return &shopPrinter{
		enabled: func() bool { return enabled },
		lookup: func(_ context.Context, host string) ([]net.IPAddr, error) {
			if ip, ok := names[host]; ok {
				return []net.IPAddr{{IP: net.ParseIP(ip)}}, nil
			}
			return nil, errors.New("no such host")
		},
		dial: func(_ context.Context, _, address string) (net.Conn, error) {
			*dialled = append(*dialled, address)
			till, printer := net.Pipe()
			go func() { data, _ := io.ReadAll(printer); printed <- data }()
			return till, nil
		},
	}, dialled, printed
}

func TestShopPrinter_SendsTheReceiptToAPrinterOnTheShopNetwork(t *testing.T) {
	p, dialled, printed := printerFor(t, true, map[string]string{"printer.shop": "192.168.1.50"})
	for _, tc := range []struct {
		req  ShopPrintRequest
		want string
	}{
		{ShopPrintRequest{Host: " 192.168.1.40 ", Data: []byte("receipt")}, "192.168.1.40:9100"},
		{ShopPrintRequest{Host: "printer.shop", Port: 9101, Data: []byte("receipt")}, "192.168.1.50:9101"},
	} {
		res, err := p.Print(context.Background(), tc.req)
		if err != nil || res.Sent != len("receipt") {
			t.Fatalf("%+v: sent %v, err %v", tc.req, res, err)
		}
		if got := <-printed; string(got) != "receipt" {
			t.Fatalf("printed %q", got)
		}
		if got := (*dialled)[len(*dialled)-1]; got != tc.want {
			t.Fatalf("dialled %s, want %s", got, tc.want)
		}
	}
}

func TestShopPrinter_RefusesEverythingButAPrinterInTheShop(t *testing.T) {
	names := map[string]string{"public.example": "93.184.216.34", "metadata.example": "169.254.169.254", "self.example": "127.0.0.1"}
	for name, tc := range map[string]struct {
		off bool
		req ShopPrintRequest
	}{
		"server outside the shop": {off: true, req: ShopPrintRequest{Host: "192.168.1.40"}},
		"public address":          {req: ShopPrintRequest{Host: "93.184.216.34"}},
		"name of a public host":   {req: ShopPrintRequest{Host: "public.example"}},
		"cloud metadata":          {req: ShopPrintRequest{Host: "metadata.example"}},
		"this server":             {req: ShopPrintRequest{Host: "self.example"}},
		"database port":           {req: ShopPrintRequest{Host: "172.18.0.2", Port: 5432}},
		"unknown name":            {req: ShopPrintRequest{Host: "nowhere"}},
		"no address":              {req: ShopPrintRequest{}},
		"too long":                {req: ShopPrintRequest{Host: "192.168.1.40", Data: make([]byte, shopPrinterMaxBytes+1)}},
	} {
		t.Run(name, func(t *testing.T) {
			p, dialled, _ := printerFor(t, !tc.off, names)
			_, err := p.Print(context.Background(), tc.req)
			if !apperr.IsClientStatus(err) || len(*dialled) != 0 {
				t.Fatalf("err %v, dialled %v; want a refusal before dialling", err, *dialled)
			}
		})
	}
}

func TestShopPrinter_SaysWhenThePrinterDoesNotAnswer(t *testing.T) {
	p, _, _ := printerFor(t, true, nil)
	p.dial = func(context.Context, string, string) (net.Conn, error) { return nil, errors.New("connection refused") }
	if _, err := p.Print(context.Background(), ShopPrintRequest{Host: "10.0.0.9"}); !apperr.IsClientStatus(err) {
		t.Fatalf("err %v, want a message the cashier can act on", err)
	}
}
