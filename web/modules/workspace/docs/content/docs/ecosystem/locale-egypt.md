---
sidebar_position: 4
---

# Egypt Locale Pack

`@linearbits/locale-egypt` ships a bilingual English/Arabic accounting, VAT, and payroll localization pack for companies provisioned in Egypt (`EGP`), compiled into `backend/internal/platform/localepack/egypt.json`.

## Contents

- **Bilingual Chart of Accounts (`src/accounts.ts`)**: Unique 4-digit codes in ascending order with English and Arabic names, account types, subtypes, parent hierarchy, and system flags.
- **Posting Account Map (`src/posting.ts`)**: Maps every ERP posting symbol required by the accounting engine to its corresponding COA account.
- **Tax Zone & VAT (`src/tax.ts`)**: Default Egypt tax zone with standard 14% VAT rule structure.
- **Payroll Income-Tax Brackets (`src/payroll.ts`)**: Contiguous EGP annual taxable income bands starting at `0`.

Quality tests (`npm --prefix addons/locale-egypt test`) cross-check every account, posting symbol, tax zone, and bracket structure against reference fixtures before embedding.
