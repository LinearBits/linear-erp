/**
 * Several companies' profit and loss and trial balance side by side with
 * their sum (`getConsolidatedStatements`), in the open company's currency.
 */
import type { ProfitLoss } from './statements';

export interface ConsolidatedCompany {
  readonly id: string;
  readonly name: string;
  readonly currency: string;
  readonly included: boolean;
  /** What one unit of its currency is worth here; 0 when no rate is known. */
  readonly rate: number;
  /** The day the rate is from; missing for a typed rate. */
  readonly rate_day?: string | undefined;
}

export interface ConsolidatedLine {
  readonly code: string;
  readonly name: string;
  readonly type: string;
  /** Debit less credit in each included company, in their order. */
  readonly amounts: readonly number[];
  /** What is taken out because the companies owe or sold it to each other. */
  readonly elimination: number;
  readonly total: number;
}

/** What two of the companies do not say the same about, in the documents' currency. */
export interface ConsolidatedMismatch {
  readonly kind: 'invoices' | 'sales' | 'paid_for';
  /** Has the money to receive, sold, or paid. */
  readonly company_id: string;
  readonly other_company_id: string;
  readonly currency: string;
  readonly amount: number;
  readonly other_amount: number;
  readonly difference: number;
}

export interface ConsolidatedStatements {
  readonly currency: string;
  readonly companies: readonly ConsolidatedCompany[];
  readonly unreadable: number;
  readonly missing_rates: readonly string[];
  readonly trial_balance: readonly ConsolidatedLine[];
  readonly total_debit: number;
  readonly total_credit: number;
  readonly profit_loss: readonly ProfitLoss[];
  readonly total_profit_loss: ProfitLoss;
  readonly elimination_profit_loss: ProfitLoss;
  readonly mismatches: readonly ConsolidatedMismatch[];
  /** How often a company here holds something about a sister company left out. */
  readonly outside_links: number;
}

/** A mismatch in words: what each of the two companies has. */
export const MISMATCH_WORDS: Readonly<
  Record<ConsolidatedMismatch['kind'], { readonly title: string; readonly other: string }>
> = {
  invoices: { title: 'Unpaid invoices', other: 'Unpaid bills' },
  sales: { title: 'Sales before tax', other: 'Purchases before tax' },
  paid_for: { title: 'Paid for the other', other: 'Owed for it' },
};

/** Whether anything between the companies was taken out of the sum. */
export function takesOut(report: ConsolidatedStatements): boolean {
  return report.trial_balance.some((line) => line.elimination !== 0);
}

/** The rates typed so far that can be used: a number above zero. */
export function usableRates(typed: Readonly<Record<string, string>>): Record<string, number> {
  const rates: Record<string, number> = {};
  for (const [currency, text] of Object.entries(typed)) {
    const rate = Number(text);
    if (text.trim() && Number.isFinite(rate) && rate > 0) rates[currency] = rate;
  }
  return rates;
}

/** The other currencies of the companies added up, each once. */
export function otherCurrencies(
  companies: readonly ConsolidatedCompany[],
  currency: string,
): readonly ConsolidatedCompany[] {
  const seen = new Set([currency]);
  return companies.filter((c) => {
    if (!c.included || seen.has(c.currency)) return false;
    seen.add(c.currency);
    return true;
  });
}
