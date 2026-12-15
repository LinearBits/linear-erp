package tender

import "testing"

func TestClassify(t *testing.T) {
	cases := []struct {
		method string
		class  Class
		key    string
	}{
		{"cash", Cash, KeyCash},
		{" CASH_PAYMENT ", Cash, KeyCash},
		{"cashless", Other, "cashless"},
		{"partial_cash", Other, "partial_cash"},
		{"card", Card, KeyCard},
		{"credit_card", Card, KeyCard},
		{"Debit Card", Card, KeyCard},
		{"visa", Card, KeyCard},
		{"stripe_terminal", Other, "stripe_terminal"},
		{"online", Card, KeyCard},
		{"mobile_payment", Card, KeyMobile},
		{"apple_pay", Card, KeyMobile},
		{"vodafone_cash", Card, KeyMobile},
		{"credit", Account, KeyAccountCredit},
		{"account_credit", Account, KeyAccountCredit},
		{"customer_credit", Account, KeyAccountCredit},
		{"on_account", Account, KeyAccountCredit},
		{"store_credit", StoreCredit, KeyStoreCredit},
		{"gift_card", GiftCard, KeyGiftCard},
		{"giftcard", GiftCard, KeyGiftCard},
		{"prepaid_gift_card", GiftCard, KeyGiftCard},
		{"loyalty_points", Loyalty, KeyLoyalty},
		{"bank_transfer", Bank, KeyBankTransfer},
		{"cheque", Bank, "cheque"},
		{"barter", Other, "barter"},
		{"split", Other, KeyUnallocated},
		{"", Unknown, "unknown"},
	}
	for _, c := range cases {
		if got := Classify(c.method); got != c.class {
			t.Errorf("Classify(%q) = %q, want %q", c.method, got, c.class)
		}
		if got := Key(c.method); got != c.key {
			t.Errorf("Key(%q) = %q, want %q", c.method, got, c.key)
		}
	}
}
