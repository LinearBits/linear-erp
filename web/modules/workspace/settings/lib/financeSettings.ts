/**
 * Settings → Finance. Two stores back it:
 * - the company row: `fiscal_year_start`, `fx_rate_max_age_days`,
 *   `prices_include_tax` columns and finance keys in its `settings` jsonb
 *   (backend `pkg/financesettings`, budgeting, subscriptions), saved with a
 *   Company update that merges into, never replaces, the jsonb;
 * - the posting profile (`getPostingAccounts` / `setPostingAccount`): the
 *   account each posting symbol books to.
 */

export const FISCAL_MONTHS = [
  'January',
  'February',
  'March',
  'April',
  'May',
  'June',
  'July',
  'August',
  'September',
  'October',
  'November',
  'December',
] as const;

/** Supplier bill terms the backend accepts (financesettings.BillTermDays). */
export const BILL_TERMS = [
  { value: 'immediate', label: 'Due on receipt' },
  { value: 'net_15', label: 'Net 15' },
  { value: 'net_30', label: 'Net 30' },
  { value: 'net_60', label: 'Net 60' },
] as const;

export const BUDGET_MODES = [
  { value: 'warn', label: 'Warn, and save over-budget documents' },
  { value: 'block', label: 'Refuse over-budget documents' },
] as const;

export type BillTerms = (typeof BILL_TERMS)[number]['value'];
export type BudgetMode = (typeof BUDGET_MODES)[number]['value'];

export const DEFAULT_DOCUMENT_CURRENCIES = ['EGP', 'USD', 'EUR', 'GBP', 'SAR', 'AED'] as const;
const DEFAULT_AGING_BUCKETS = [30, 60, 90] as const;
const DEFAULT_FX_AGE = 31;
const DEFAULT_GRACE_DAYS = 7;
const MAX_AGING_BUCKETS = 6;
const MAX_AGING_DAYS = 3650;
const MAX_DOCUMENT_CURRENCIES = 30;

export interface FinanceForm {
  readonly fiscalYearStart: number;
  readonly fxRateMaxAgeDays: number;
  readonly pricesIncludeTax: boolean;
  readonly billTerms: BillTerms;
  readonly agingBuckets: readonly number[];
  /** Foreign currencies documents may use; the base is always allowed. */
  readonly documentCurrencies: readonly string[];
  readonly budgetEnforcement: BudgetMode;
  readonly subscriptionGraceDays: number;
  readonly subscriptionEmailInvoices: boolean;
}

type Row = Readonly<Record<string, unknown>> | null | undefined;

/** The company's `settings` jsonb as an object (tolerates JSON text); `{}` when absent. */
export function readCompanySettings(company: Row): Record<string, unknown> {
  let raw = company?.['settings'];
  if (typeof raw === 'string') {
    try {
      raw = JSON.parse(raw) as unknown;
    } catch {
      return {};
    }
  }
  return raw && typeof raw === 'object' && !Array.isArray(raw)
    ? { ...(raw as Record<string, unknown>) }
    : {};
}

function wholeIn(value: unknown, lo: number, hi: number): number | null {
  const n = typeof value === 'string' && value.trim() !== '' ? Number(value) : value;
  return typeof n === 'number' && Number.isInteger(n) && n >= lo && n <= hi ? n : null;
}

/** Rising whole day limits (1–6 of them, 1–3650); null when they are not. */
function normalizeAgingBuckets(value: unknown): number[] | null {
  if (!Array.isArray(value) || value.length === 0 || value.length > MAX_AGING_BUCKETS) return null;
  const out: number[] = [];
  for (const v of value) {
    const n = wholeIn(v, 1, MAX_AGING_DAYS);
    if (n === null || (out.length > 0 && n <= out[out.length - 1]!)) return null;
    out.push(n);
  }
  return out;
}

/** "30, 60, 90" → [30, 60, 90]; null unless 1–6 rising whole numbers of days. */
export function parseAgingText(text: string): number[] | null {
  const parts = text
    .split(/[,،\s]+/)
    .map((p) => p.trim())
    .filter(Boolean);
  return normalizeAgingBuckets(parts.map((p) => (/^\d+$/.test(p) ? Number(p) : NaN)));
}

/** Column names for the limits: "Not yet due", "1–30", …, "Over 90". */
export function agingLabels(limits: readonly number[]): string[] {
  const out = ['Not yet due'];
  let from = 1;
  for (const limit of limits) {
    out.push(`${from}–${limit}`);
    from = limit + 1;
  }
  out.push(`Over ${limits[limits.length - 1] ?? 0}`);
  return out;
}

/** Upper-cased, de-duplicated three-letter codes; null when any code is not one. */
function normalizeCurrencies(value: unknown): string[] | null {
  if (!Array.isArray(value) || value.length > MAX_DOCUMENT_CURRENCIES) return null;
  const out: string[] = [];
  for (const v of value) {
    if (typeof v !== 'string') return null;
    const code = v.trim().toUpperCase();
    if (!/^[A-Z]{3}$/.test(code)) return null;
    if (!out.includes(code)) out.push(code);
  }
  return out;
}

/** The form as the company row holds it; unreadable values fall back to the backend defaults. */
export function readFinanceForm(company: Row): FinanceForm {
  const settings = readCompanySettings(company);
  const terms =
    typeof settings['default_bill_terms'] === 'string' ? settings['default_bill_terms'].trim() : '';
  return {
    fiscalYearStart: wholeIn(company?.['fiscal_year_start'], 1, 12) ?? 1,
    fxRateMaxAgeDays: wholeIn(company?.['fx_rate_max_age_days'], 1, 366) ?? DEFAULT_FX_AGE,
    pricesIncludeTax: company?.['prices_include_tax'] === true,
    billTerms: (BILL_TERMS.find((t) => t.value === terms)?.value ?? 'net_30') as BillTerms,
    agingBuckets: normalizeAgingBuckets(settings['aging_buckets']) ?? [...DEFAULT_AGING_BUCKETS],
    documentCurrencies:
      settings['document_currencies'] === undefined || settings['document_currencies'] === null
        ? [...DEFAULT_DOCUMENT_CURRENCIES]
        : (normalizeCurrencies(settings['document_currencies']) ?? [
            ...DEFAULT_DOCUMENT_CURRENCIES,
          ]),
    budgetEnforcement: settings['budget_enforcement'] === 'block' ? 'block' : 'warn',
    subscriptionGraceDays:
      wholeIn(settings['subscription_grace_days'], 0, 3650) ?? DEFAULT_GRACE_DAYS,
    subscriptionEmailInvoices: settings['subscription_email_invoices'] === true,
  };
}

/**
 * The Company update for `form`, merged into the fresh row's `settings` so
 * keys saved elsewhere survive. The base currency is never in the document
 * currency list.
 */
export function buildFinanceUpdate(
  fresh: Row,
  form: FinanceForm,
  baseCurrency: string,
): Record<string, unknown> {
  const settings = readCompanySettings(fresh);
  const base = baseCurrency.trim().toUpperCase();
  settings['default_bill_terms'] = form.billTerms;
  settings['aging_buckets'] = [...form.agingBuckets];
  settings['document_currencies'] = (normalizeCurrencies(form.documentCurrencies) ?? []).filter(
    (code) => code !== base,
  );
  settings['budget_enforcement'] = form.budgetEnforcement;
  settings['subscription_grace_days'] = form.subscriptionGraceDays;
  settings['subscription_email_invoices'] = form.subscriptionEmailInvoices;
  return {
    fiscal_year_start: form.fiscalYearStart,
    fx_rate_max_age_days: form.fxRateMaxAgeDays,
    prices_include_tax: form.pricesIncludeTax,
    settings,
  };
}

/* ── Posting profile ─────────────────────────────────────────────────── */

export interface PostingAccountRow {
  readonly symbol: string;
  readonly label: string;
  readonly accountType: string;
  readonly accountId: string;
}

const ACCOUNT_TYPE_ORDER = ['asset', 'liability', 'equity', 'revenue', 'expense'] as const;

const ACCOUNT_TYPE_LABEL: Readonly<Record<string, string>> = {
  asset: 'Assets',
  liability: 'Liabilities',
  equity: 'Equity',
  revenue: 'Revenue',
  expense: 'Expenses',
};

function accountTypeLabel(type: string): string {
  return ACCOUNT_TYPE_LABEL[type] ?? type.charAt(0).toUpperCase() + type.slice(1);
}

/** `getPostingAccounts` → one row per posting symbol, in the server's order. */
export function readPostingAccounts(payload: unknown): PostingAccountRow[] {
  const items =
    payload && typeof payload === 'object' ? (payload as Record<string, unknown>)['items'] : null;
  if (!Array.isArray(items)) return [];
  const out: PostingAccountRow[] = [];
  for (const raw of items) {
    if (!raw || typeof raw !== 'object') continue;
    const row = raw as Record<string, unknown>;
    const symbol = typeof row['symbol'] === 'string' ? row['symbol'] : '';
    if (!symbol) continue;
    out.push({
      symbol,
      label: typeof row['label'] === 'string' && row['label'] ? row['label'] : symbol,
      accountType: typeof row['account_type'] === 'string' ? row['account_type'].toLowerCase() : '',
      accountId: typeof row['account_id'] === 'string' ? row['account_id'].trim() : '',
    });
  }
  return out;
}

export interface PostingGroup {
  readonly type: string;
  readonly label: string;
  readonly rows: readonly PostingAccountRow[];
  readonly missing: number;
}

/** Rows grouped by account type (assets first), each with how many are unset. */
export function groupPostingAccounts(rows: readonly PostingAccountRow[]): PostingGroup[] {
  const types = [
    ...ACCOUNT_TYPE_ORDER.filter((t) => rows.some((r) => r.accountType === t)),
    ...new Set(
      rows
        .map((r) => r.accountType)
        .filter((t) => !(ACCOUNT_TYPE_ORDER as readonly string[]).includes(t)),
    ),
  ];
  return types.map((type) => {
    const inType = rows.filter((r) => r.accountType === type);
    return {
      type,
      label: accountTypeLabel(type),
      rows: inType,
      missing: inType.filter((r) => !r.accountId).length,
    };
  });
}

export function missingPostingAccounts(rows: readonly PostingAccountRow[]): number {
  return rows.filter((r) => !r.accountId).length;
}

/** `empty` before a chart of accounts fills the profile, `missing` while a symbol has no account. */
export function postingState(rows: readonly PostingAccountRow[]): 'empty' | 'missing' | 'complete' {
  if (rows.length === 0) return 'empty';
  return missingPostingAccounts(rows) > 0 ? 'missing' : 'complete';
}
