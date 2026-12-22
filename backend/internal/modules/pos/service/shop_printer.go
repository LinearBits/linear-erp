package service

import (
	"context"
	"net"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/pkg/apperr"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// shopPrinterEnv turns on printing from this server to a receipt printer on
// its own network. Only a server that runs inside the shop can reach one, so
// it is off unless the shop install sets it.
const shopPrinterEnv = "POS_NETWORK_PRINTER"

const (
	shopPrinterTimeout  = 10 * time.Second
	shopPrinterMaxBytes = 700 << 10
	// Receipt printers listen on 9100, and print servers with several outlets
	// on the ports after it. Nothing else on the shop's network can be dialled.
	shopPrinterFirstPort = 9100
	shopPrinterLastPort  = 9109
)

// ShopPrintRequest carries ESC/POS bytes for a printer on the shop's network.
// No data only checks that the printer answers.
type ShopPrintRequest struct {
	Host string `json:"host"`
	Port int    `json:"port,omitempty"`
	Data []byte `json:"data,omitempty"`
}

type ShopPrintResult struct {
	Sent int `json:"sent"`
}

type shopPrinter struct {
	enabled func() bool
	lookup  func(ctx context.Context, host string) ([]net.IPAddr, error)
	dial    func(ctx context.Context, network, address string) (net.Conn, error)
}

func newShopPrinter() *shopPrinter {
	dialer := &net.Dialer{Timeout: 5 * time.Second}
	return &shopPrinter{
		enabled: func() bool {
			on, _ := strconv.ParseBool(strings.TrimSpace(os.Getenv(shopPrinterEnv)))
			return on
		},
		lookup: net.DefaultResolver.LookupIPAddr,
		dial:   dialer.DialContext,
	}
}

// Print sends the bytes to the printer and waits until they are handed over.
func (p *shopPrinter) Print(ctx context.Context, req ShopPrintRequest) (*ShopPrintResult, error) {
	if !p.enabled() {
		return nil, apperr.Validation("Printing to a network printer works only when LinearBits runs on a computer in the shop. Connect the printer by USB, or print through the computer's own printer.")
	}
	port := req.Port
	if port == 0 {
		port = shopPrinterFirstPort
	}
	if port < shopPrinterFirstPort || port > shopPrinterLastPort {
		return nil, apperr.Validation("A receipt printer's port is between 9100 and 9109. Most use 9100.")
	}
	if len(req.Data) > shopPrinterMaxBytes {
		return nil, apperr.Validation("The receipt is too long to print.")
	}
	ctx, cancel := context.WithTimeout(ctx, shopPrinterTimeout)
	defer cancel()
	ip, err := p.resolve(ctx, req.Host)
	if err != nil {
		return nil, err
	}
	conn, err := p.dial(ctx, "tcp", net.JoinHostPort(ip.String(), strconv.Itoa(port)))
	if err != nil {
		return nil, notAnswering()
	}
	defer func() { _ = conn.Close() }()
	if deadline, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(deadline)
	}
	sent, err := conn.Write(req.Data)
	if err != nil {
		return nil, notAnswering()
	}
	return &ShopPrintResult{Sent: sent}, nil
}

func notAnswering() error {
	return apperr.Validation("The printer does not answer. Check that it is on, connected to the shop's network, and that its address is right.")
}

// resolve accepts only an address on a private network, and hands back the
// address itself so a name cannot point elsewhere by the time it is dialled.
func (p *shopPrinter) resolve(ctx context.Context, host string) (net.IP, error) {
	host = strings.TrimSpace(host)
	if host == "" {
		return nil, apperr.Validation("Enter the printer's address.")
	}
	found := []net.IPAddr{{IP: net.ParseIP(host)}}
	if found[0].IP == nil {
		var err error
		if found, err = p.lookup(ctx, host); err != nil {
			return nil, apperr.Validation("The printer's name was not found on the network. Use its IP address.")
		}
	}
	for _, addr := range found {
		if addr.IP.IsPrivate() {
			return addr.IP, nil
		}
	}
	return nil, apperr.Validation("The printer must be on the shop's own network, such as 192.168.1.100.")
}

// RegisterShopPrinterFunctions registers printToShopPrinter (pos:view: anyone
// who sells at the till may print).
func RegisterShopPrinterFunctions(registry *functions.Registry) {
	functions.RegisterTyped(registry, "printToShopPrinter", newShopPrinter().Print,
		functions.WithPermission("pos", plugincaps.ActionView))
}
