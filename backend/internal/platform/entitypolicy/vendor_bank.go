package entitypolicy

// VendorBankFields are the bank details a supplier is paid to. Most roles can
// view suppliers; only holders of vendorbank:view see these, and only holders
// of vendorbank:edit set them: a changed account number redirects a payment.
var VendorBankFields = []string{"bank_name", "bank_account_number", "iban", "swift"}
