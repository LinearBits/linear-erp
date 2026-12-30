import { currencyMinorUnits } from '@erp/kit/format';

/**
 * A supplier's credit against one bill (`previewSupplierCreditNote`,
 * `createSupplierCreditNote`): what is typed for each line, and the request.
 * Amounts are before tax; the server adds the tax the bill line was charged.
 */

export interface CreditableLine {
  readonly line: number;
  readonly description: string;
  readonly booked_to?: string;
  readonly amount: number;
  readonly tax: number;
  /** What earlier credit notes left of `amount`. */
  readonly left: number;
}

export interface SupplierCreditPreview {
  readonly bill_id: string;
  readonly bill_number: string;
  readonly bill_date: string;
  readonly supplier_id: string;
  readonly supplier_name: string;
  readonly currency: string;
  readonly total: number;
  readonly balance_due: number;
  readonly credited: number;
  readonly lines: readonly CreditableLine[];
  readonly drafts: readonly { readonly id: string; readonly total: number }[];
}

export interface SupplierCreditResult {
  readonly credit_note_id: string;
  readonly credit_note_number?: string;
  readonly bill_number: string;
  readonly status: string;
  readonly currency: string;
  readonly total: number;
  readonly applied_to_bill: number;
  readonly applied_elsewhere: number;
  readonly left_with_supplier: number;
  readonly bill_balance: number;
}

export interface CreditForm {
  /** The amount typed for each bill line, by position. */
  readonly amounts: Readonly<Record<number, string>>;
  readonly reason: string;
  readonly reference: string;
  readonly date: string;
}

export type CreditProblem = { readonly line: number | 'reason' | 'lines'; readonly text: string };

const typed = (value: string | undefined) => (value ?? '').trim();

export function creditShare(
  preview: SupplierCreditPreview,
  percent: number,
): Record<number, string> {
  const digits = currencyMinorUnits(preview.currency);
  const scale = 10 ** digits;
  const amounts: Record<number, string> = {};
  for (const line of preview.lines) {
    const minor = Math.round((Math.round(line.left * scale) * percent) / 100);
    if (minor > 0) amounts[line.line] = (minor / scale).toFixed(digits);
  }
  return amounts;
}

/** The first thing to fix before the credit is recorded, or null. */
export function creditProblem(
  preview: SupplierCreditPreview,
  form: CreditForm,
  money: (value: number) => string,
): CreditProblem | null {
  let any = false;
  const digits = currencyMinorUnits(preview.currency);
  for (const line of preview.lines) {
    const raw = typed(form.amounts[line.line]);
    if (!raw) continue;
    any = true;
    const amount = Number(raw);
    if (!/^\d*(?:\.\d+)?$/.test(raw) || !Number.isFinite(amount) || amount <= 0)
      return { line: line.line, text: 'Enter an amount above zero, or leave it empty.' };
    if (amount !== Number(amount.toFixed(digits)))
      return { line: line.line, text: `Use ${money(1 / 10 ** digits)} increments.` };
    if (amount > line.left + 1e-9)
      return { line: line.line, text: `Only ${money(line.left)} is left to credit.` };
  }
  if (!any) return { line: 'lines', text: 'Enter the credit on at least one line.' };
  if (!form.reason.trim()) return { line: 'reason', text: 'Say why the supplier credited it.' };
  return null;
}

/** About what the credit comes to with tax; the server works out the exact total. */
export function creditEstimate(preview: SupplierCreditPreview, form: CreditForm): number {
  return preview.lines.reduce((sum, line) => {
    const amount = Number(typed(form.amounts[line.line]));
    if (!(amount > 0)) return sum;
    return sum + amount + (line.amount > 0 ? (amount * line.tax) / line.amount : 0);
  }, 0);
}

export function creditRequest(
  preview: SupplierCreditPreview,
  form: CreditForm,
  draft: boolean,
): Record<string, unknown> {
  return {
    bill_id: preview.bill_id,
    lines: preview.lines.flatMap((line) => {
      const raw = typed(form.amounts[line.line]);
      return raw ? [{ line: line.line, amount: Number(raw) }] : [];
    }),
    reason: form.reason.trim(),
    ...(form.reference.trim() ? { supplier_reference: form.reference.trim() } : {}),
    ...(form.date ? { date: form.date } : {}),
    ...(draft ? { draft: true } : {}),
  };
}

/** Where an issued credit went, in one sentence. */
export function creditOutcomeText(
  result: SupplierCreditResult,
  money: (value: number) => string,
): string {
  const parts = [
    result.applied_to_bill > 0
      ? `${money(result.applied_to_bill)} came off ${result.bill_number}`
      : '',
    result.applied_elsewhere > 0
      ? `${money(result.applied_elsewhere)} settled the supplier’s other bills`
      : '',
    result.left_with_supplier > 0
      ? `${money(result.left_with_supplier)} stays with the supplier for their next bill`
      : '',
  ].filter(Boolean);
  return parts.length ? `${parts.join(', ')}.` : '';
}
