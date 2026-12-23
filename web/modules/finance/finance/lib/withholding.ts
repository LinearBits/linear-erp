/**
 * Tax deducted at source: held back from a supplier's payment and owed to the
 * tax authority, or held back by a customer and recoverable from it. The
 * company enters every rate (Withholding types); the server works the tax out
 * (`getPaymentWithholding`) and the person recording the payment may correct it.
 */
import type { Kind } from './paymentForm';

export type WithholdingSide = 'supplier' | 'customer';

export interface WithholdingType {
  readonly id: string;
  readonly code: string;
  readonly name: string;
  readonly rate: number;
  readonly minimum_amount: number;
}

/** `getPaymentWithholding`. */
export interface PaymentWithholding {
  readonly types: readonly WithholdingType[];
  readonly withholding_type_id: string;
  readonly withholding_base: number;
  readonly withholding_amount: number;
  readonly net_amount: number;
  readonly below_minimum: boolean;
}

/** What the person changed; null fields follow the server. */
export interface WithholdingEdits {
  readonly typeId: string | null;
  readonly base: string | null;
  readonly tax: string | null;
}

export const NO_WITHHOLDING_EDITS: WithholdingEdits = { typeId: null, base: null, tax: null };

export function withholdingSide(kind: Kind): WithholdingSide {
  return kind === 'receipt' ? 'customer' : 'supplier';
}

export interface WithholdingDraft {
  readonly typeId: string;
  readonly base: string;
  readonly tax: string;
  /** What moves as cash. */
  readonly net: number;
}

const fixed = (value: number, decimals: number) => String(Number(value.toFixed(decimals)));

/** The tax as the form shows it: the server's answer under the person's edits. */
export function withholdingDraft(
  answer: PaymentWithholding | undefined,
  edits: WithholdingEdits,
  amount: number,
  decimals: number,
): WithholdingDraft {
  const typeId = answer?.below_minimum ? '' : (edits.typeId ?? answer?.withholding_type_id ?? '');
  if (!typeId) return { typeId: '', base: '', tax: '', net: amount };
  const suggested = answer?.withholding_type_id === typeId ? answer : undefined;
  const base = edits.base ?? (suggested ? fixed(suggested.withholding_base, decimals) : '');
  const rate = answer?.types.find((t) => t.id === typeId)?.rate ?? 0;
  const tax =
    edits.tax ??
    (edits.base === null
      ? suggested
        ? fixed(suggested.withholding_amount, decimals)
        : ''
      : fixed((Number(edits.base) * rate) / 100 || 0, decimals));
  const held = Number(tax);
  return {
    typeId,
    base,
    tax,
    net: Number((amount - (Number.isFinite(held) ? held : 0)).toFixed(decimals)),
  };
}

export type WithholdingField = 'withholding_base' | 'withholding_amount';

/** The payment fields of the tax deducted, none when there is none, or what to fix. */
export function withholdingPayload(
  draft: WithholdingDraft,
  amount: number,
):
  | { readonly payload: Readonly<Record<string, string | number>> }
  | { readonly field: WithholdingField; readonly error: string } {
  if (!draft.typeId) return { payload: {} };
  const tax = Number(draft.tax);
  if (!draft.tax.trim() || !Number.isFinite(tax) || tax < 0) {
    return { field: 'withholding_amount', error: 'Enter the tax deducted, or choose no tax.' };
  }
  if (tax === 0) return { payload: {} };
  if (tax >= amount) {
    return { field: 'withholding_amount', error: 'The tax must be less than the payment.' };
  }
  const base = Number(draft.base);
  if (!draft.base.trim() || !Number.isFinite(base) || base < tax || base > amount) {
    return {
      field: 'withholding_base',
      error: 'Enter the amount before VAT: at least the tax, at most the payment.',
    };
  }
  return {
    payload: {
      withholding_type_id: draft.typeId,
      withholding_base: base,
      withholding_amount: tax,
    },
  };
}

/** One row of `getWithholdingReport`; a void is a row of its own, below zero. */
export interface WithholdingRow {
  readonly payment_id: string;
  readonly payment_number: string;
  readonly date: string;
  readonly party_id: string;
  readonly party_name: string;
  readonly party_tax_id: string;
  readonly document_number: string;
  readonly type_code: string;
  readonly type_name: string;
  readonly rate: number;
  readonly base: number;
  readonly withheld: number;
  readonly certificate_number: string;
  readonly certificate_date: string;
  readonly voided: boolean;
  readonly reversal: boolean;
}

export interface WithholdingReport {
  readonly side: WithholdingSide;
  readonly date_from: string;
  readonly date_to: string;
  readonly rows: readonly WithholdingRow[];
  readonly base: number;
  readonly withheld: number;
  readonly missing_certificates: number;
}

export const WITHHOLDING_CSV_HEADER = [
  'Date',
  'Payment',
  'Name',
  'Tax number',
  'Bill or invoice',
  'Type',
  'Rate %',
  'Amount before VAT',
  'Tax deducted',
  'Certificate',
  'Certificate date',
  'Note',
] as const;

export function withholdingCsvRow(row: WithholdingRow, decimals: number): (string | number)[] {
  return [
    row.date,
    row.payment_number,
    row.party_name,
    row.party_tax_id,
    row.document_number,
    row.type_code,
    row.rate,
    row.base.toFixed(decimals),
    row.withheld.toFixed(decimals),
    row.certificate_number,
    row.certificate_date,
    row.reversal ? 'Payment voided' : '',
  ];
}

/** A customer payment whose certificate has not come. */
export function missesCertificate(row: WithholdingRow): boolean {
  return !row.voided && !row.certificate_number;
}
