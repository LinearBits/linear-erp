/** The five account classes of the LinearBits ERP chart of accounts. */
export type AccountType = 'asset' | 'liability' | 'equity' | 'revenue' | 'expense';

/** One account of the chart of accounts. */
export interface Account {
  /** Account code, unique in the chart. */
  code: string;
  /** English name. */
  nameEn: string;
  /** Arabic name. */
  nameAr: string;
  type: AccountType;
  /** The ERP account subtype the posting engine classifies the account by. */
  subtype: string;
  /** A system account backs the ERP's posting engine. */
  system: boolean;
  /** Code of the parent account; null for a top-level account. */
  parent: string | null;
}

/** The account a posting symbol (what a posting books to) defaults to. */
export interface PostingAccount {
  /** ERP posting symbol, such as `cash` or `sales_tax_payable`. */
  symbol: string;
  /** Code of the chart account the symbol maps to. */
  code: string;
}

/** A tax charged on every taxable line of a sale in its zone. */
export interface TaxRule {
  /** Short code printed on documents. */
  code: string;
  name: string;
  /** Rate in percent. */
  rate: number;
}

/** A tax zone and the rules it charges. */
export interface TaxZone {
  /** Stable identifier of the zone within this pack. */
  id: string;
  name: string;
  description: string;
  /** ISO 3166-1 alpha-2 country code. */
  countryCode: string;
  /** The zone a company's documents use unless another applies. */
  isDefault: boolean;
  rules: TaxRule[];
}

/**
 * A band of the progressive income tax payroll withholds. Bounds are annual
 * taxable income in the pack's currency; a band taxes income from `from` up
 * to `upTo`, and the top band has no upper bound.
 */
export interface PayrollBracket {
  name: string;
  from: number;
  upTo: number | null;
  /** Rate in percent. */
  rate: number;
}

/** A country localization pack for the LinearBits ERP. */
export interface Locale {
  /** Pack identifier. */
  id: string;
  /** English country name. */
  name: string;
  /** ISO 3166-1 alpha-2 country code. */
  country: string;
  /** ISO 4217 currency code of the company's books. */
  currency: string;
  accounts: Account[];
  postingAccounts: PostingAccount[];
  taxZones: TaxZone[];
  payrollBrackets: PayrollBracket[];
}
