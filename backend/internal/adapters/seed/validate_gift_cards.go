package seed

import (
	"fmt"
	"math"
	"os"
	"sort"
	"strings"
	"time"
)

const (
	giftCardsCRMFile    = "crm/gift_cards.json"
	giftCardsStubFile   = "stub/giftcards/gift_cards.json"
	giftCardLedgersFile = "stub/giftcards/gift_card_transactions.json"
	giftCardPinsFile    = "stub/giftcards/gift_card_pins.json"
)

func loadGiftCardSeedRows(root, profile, file string) ([]map[string]any, error) {
	rows, err := LoadMergedJSON(root, profile, file)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("%s: read: %w", file, err)
	}
	return rows, nil
}

func giftCardSeedMoney(row map[string]any, field, file, id string) (float64, error) {
	value, ok := requiredLedgerNumber(row, field)
	if !ok || math.IsNaN(value) || math.IsInf(value, 0) || value < 0 || math.Abs(value*10000-math.Round(value*10000)) > 0.000001 {
		return 0, fmt.Errorf("%s: %s %s must be a nonnegative amount with at most four decimal places", file, id, field)
	}
	return value, nil
}

func sameGiftCardSeedMoney(a, b float64) bool {
	return math.Round(a*10000) == math.Round(b*10000)
}

func validateGiftCardSeedContract(root, profile string) error {
	crm, err := loadGiftCardSeedRows(root, profile, giftCardsCRMFile)
	if err != nil {
		return err
	}
	stubs, err := loadGiftCardSeedRows(root, profile, giftCardsStubFile)
	if err != nil {
		return err
	}
	ledgers, err := loadGiftCardSeedRows(root, profile, giftCardLedgersFile)
	if err != nil {
		return err
	}
	pins, err := loadGiftCardSeedRows(root, profile, giftCardPinsFile)
	if err != nil {
		return err
	}
	type cardBalance struct{ initial, current float64 }
	cards := make(map[string]cardBalance, len(crm)+len(stubs))
	for _, row := range append(crm, stubs...) {
		key := seedScopeKey(row, "id")
		id := strVal(row["id"])
		if key == "" || strings.TrimSpace(strVal(row["card_number"])) == "" || strings.TrimSpace(strVal(row["currency"])) == "" {
			return fmt.Errorf("gift_cards: %s requires tenant, company, card number, and currency", id)
		}
		if _, present := row["pin"]; present {
			return fmt.Errorf("gift_cards: %s must not store a plaintext PIN", id)
		}
		if _, exists := cards[key]; exists {
			return fmt.Errorf("gift_cards: duplicate card %s in one company", id)
		}
		switch strVal(row["status"]) {
		case "ACTIVE", "EXHAUSTED", "CANCELLED", "EXPIRED":
		default:
			return fmt.Errorf("gift_cards: %s has invalid status", id)
		}
		initial, err := giftCardSeedMoney(row, "initial_balance", "gift_cards", id)
		if err != nil {
			return err
		}
		current, err := giftCardSeedMoney(row, "balance", "gift_cards", id)
		if err != nil {
			return err
		}
		cards[key] = cardBalance{initial: initial, current: current}
	}
	pinned := make(map[string]bool, len(pins))
	for _, row := range pins {
		key := seedScopeKey(row, "gift_card_id")
		if _, exists := cards[key]; !exists || key == "" {
			return fmt.Errorf("%s: gift_card_id %s has no card in the same company", giftCardPinsFile, strVal(row["gift_card_id"]))
		}
		if pinned[key] {
			return fmt.Errorf("%s: duplicate PIN for gift_card_id %s", giftCardPinsFile, strVal(row["gift_card_id"]))
		}
		hash := strVal(row["pin_hash"])
		if len(hash) != 60 || !strings.HasPrefix(hash, "$2a$") {
			return fmt.Errorf("%s: gift_card_id %s needs a bcrypt PIN hash", giftCardPinsFile, strVal(row["gift_card_id"]))
		}
		pinned[key] = true
	}
	for key := range cards {
		if !pinned[key] {
			return fmt.Errorf("gift_cards: card %s has no hashed PIN", key)
		}
	}
	type ledgerRow struct {
		at     time.Time
		id     string
		kind   string
		amount float64
		after  float64
	}
	byCard := make(map[string][]ledgerRow)
	for _, row := range ledgers {
		key := seedScopeKey(row, "gift_card_id")
		if _, exists := cards[key]; !exists || key == "" {
			return fmt.Errorf("%s: gift_card_id %s has no card in the same company", giftCardLedgersFile, strVal(row["gift_card_id"]))
		}
		id := strVal(row["id"])
		amount, ok := requiredLedgerNumber(row, "amount")
		after, afterErr := giftCardSeedMoney(row, "balance_after", giftCardLedgersFile, id)
		if !ok || math.IsNaN(amount) || math.IsInf(amount, 0) || afterErr != nil {
			return fmt.Errorf("%s: %s has invalid amount or balance_after", giftCardLedgersFile, id)
		}
		kind := strVal(row["transaction_type"])
		if !((kind == "ISSUE" && amount >= 0) || ((kind == "LOAD" || kind == "REFUND") && amount > 0) || ((kind == "REDEEM" || kind == "VOID") && amount < 0)) {
			return fmt.Errorf("%s: %s has invalid transaction type or amount sign", giftCardLedgersFile, id)
		}
		refType, refID := row["reference_type"], row["reference_id"]
		if (refType == nil) != (refID == nil) || (refType != nil && (strings.TrimSpace(strVal(refType)) == "" || strings.TrimSpace(strVal(refID)) == "")) {
			return fmt.Errorf("%s: %s has an incomplete reference", giftCardLedgersFile, id)
		}
		at, err := time.Parse(time.RFC3339Nano, strVal(row["created_at"]))
		if err != nil {
			return fmt.Errorf("%s: %s has invalid created_at: %w", giftCardLedgersFile, id, err)
		}
		byCard[key] = append(byCard[key], ledgerRow{at: at, id: id, kind: kind, amount: amount, after: after})
	}
	for key, card := range cards {
		rows := byCard[key]
		sort.Slice(rows, func(i, j int) bool {
			if rows[i].at.Equal(rows[j].at) {
				return rows[i].id < rows[j].id
			}
			return rows[i].at.Before(rows[j].at)
		})
		balance := 0.0
		for index, row := range rows {
			if index == 0 && (row.kind != "ISSUE" || !sameGiftCardSeedMoney(row.amount, card.initial)) {
				return fmt.Errorf("%s: card %s needs an opening ISSUE matching initial_balance", giftCardLedgersFile, key)
			}
			balance += row.amount
			if !sameGiftCardSeedMoney(balance, row.after) {
				return fmt.Errorf("%s: card %s has a broken balance_after at %s", giftCardLedgersFile, key, row.id)
			}
		}
		if !sameGiftCardSeedMoney(balance, card.current) {
			return fmt.Errorf("gift_cards: card %s balance does not match its ledger", key)
		}
	}
	return nil
}
