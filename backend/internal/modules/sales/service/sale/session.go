package sale

import "github.com/LinearBits/linear-erp/internal/pkg/tender"

// IsCashMethod reports whether method is a drawer-cash tender (shared
// classifier: "partial_cash", "cashless" etc. are not).
func IsCashMethod(m string) bool { return tender.IsCash(m) }

// IsCardMethod reports whether method is a card-like electronic tender: card,
// mobile wallet or online gateway. Account ("credit"), store credit, gift-card
// and loyalty tenders are not.
func IsCardMethod(m string) bool { return tender.IsCard(m) }

// CashCardDeltas is the sale's drawer-cash, card-terminal and mobile-wallet
// increments for its cashier session.
func CashCardDeltas(p Params) (cashDelta, cardDelta, mobileDelta float64) {
	cashDelta = p.CashNet.InexactFloat64()
	for _, t := range p.Tenders {
		switch {
		case tender.IsMobile(t.Method):
			mobileDelta += t.Amount.InexactFloat64()
		case IsCardMethod(t.Method):
			cardDelta += t.Amount.InexactFloat64()
		}
	}
	return cashDelta, cardDelta, mobileDelta
}
