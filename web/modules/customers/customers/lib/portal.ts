import type { EntityPage } from '@erp-platform/api/client';
import { num, text } from './customer360';
import { addMoney, companyRate, sumMoney, type MoneyMix } from './money';

type Read = Pick<EntityPage, 'items' | 'total'> | undefined;

/**
 * The portal's headline figures, from the pages of sales, orders, and
 * invoices it read, in the company currency (and per currency for invoices
 * that cannot be converted).
 */
interface PortalSummary {
  /** Money spent on the rows read: till sales and the invoices not raised for one. */
  readonly spent: MoneyMix;
  /** How many till sales and invoices `spent` adds up. */
  readonly spentSales: number;
  readonly spentInvoices: number;
  /** The server holds more rows than the portal read, so `spent` covers the latest only. */
  readonly spentCapped: boolean;
  /** Purchases on record: till sales, or sales orders when there are none. */
  readonly purchases: number;
  /** `spent` in the company currency per row it adds up. */
  readonly average: number;
  /** What the invoices read still have due. */
  readonly openBalance: MoneyMix;
  readonly balanceCapped: boolean;
}

const capped = (read: Read) => read !== undefined && read.total > read.items.length;

type Row = Readonly<Record<string, unknown>>;

const statusOf = (row: Row) => String(row['status'] ?? '').toLowerCase();
/** Till sales not paid yet or undone in full: nothing was spent on them. */
const UNDONE_SALE = new Set(['pending', 'voided', 'cancelled', 'refunded']);
/** Invoices never issued or taken back: they keep their balance, but nothing is owed on them. */
const UNBILLED_INVOICE = new Set(['draft', 'voided', 'cancelled']);

const saleStands = (row: Row) => !UNDONE_SALE.has(statusOf(row));
/** Whether an invoice was issued and still stands (not a draft, voided, or cancelled). */
export const invoiceBilled = (row: Row) => !UNBILLED_INVOICE.has(statusOf(row));

/** What the customer still owes on an invoice: its balance, unless it was never billed. */
export function invoiceOwed(row: Row): number {
  return invoiceBilled(row) ? Math.max(0, num(row['balance_due'])) : 0;
}

/**
 * The headline figures in the company currency (`currency`). Spent adds the
 * till sales and the billed invoices; an invoice checkout raised for a till
 * sale (`sale_id`) is the same money as the sale, so it is counted once.
 */
export function portalSummary(
  sales: Read,
  orders: Read,
  invoices: Read,
  currency?: string | undefined,
): PortalSummary {
  const total = (row: Row) => num(row['total']);
  const standing = (sales?.items ?? []).filter(saleStands);
  const billed = (invoices?.items ?? []).filter(
    (row) => invoiceBilled(row) && !text(row['sale_id']),
  );
  const spent = addMoney(sumMoney(standing, total, currency), sumMoney(billed, total, currency));
  const converted = [...standing, ...billed].filter(
    (row) => companyRate(row, currency) !== null,
  ).length;
  return {
    spent,
    spentSales: standing.length,
    spentInvoices: billed.length,
    spentCapped: capped(sales) || capped(invoices),
    purchases: (sales?.total ?? 0) || (orders?.total ?? 0),
    average: converted > 0 ? spent.base / converted : 0,
    openBalance: sumMoney(invoices?.items ?? [], invoiceOwed, currency),
    balanceCapped: capped(invoices),
  };
}

/**
 * Which headline figures stand when a read came back with an error and no
 * rows: a figure built on a failed read is unknown, not zero.
 */
export function knownFigures(
  sales: Read,
  failed: { readonly sales: boolean; readonly orders: boolean; readonly invoices: boolean },
): { readonly spent: boolean; readonly purchases: boolean; readonly balance: boolean } {
  return {
    spent: !failed.sales && !failed.invoices,
    purchases: !failed.sales && ((sales?.total ?? 0) > 0 || !failed.orders),
    balance: !failed.invoices,
  };
}

/**
 * The customer whose email is `email`, whatever its case. The list search
 * also matches part of an address (`ann@shop.com` inside `joann@shop.com`),
 * so its first row is not always the one asked for.
 */
export function customerWithEmail<T extends Readonly<Record<string, unknown>>>(
  rows: readonly T[],
  email: string,
): T | null {
  const wanted = email.trim().toLowerCase();
  if (!wanted) return null;
  return (
    rows.find((row) => {
      const own = row['email'];
      return typeof own === 'string' && own.trim().toLowerCase() === wanted;
    }) ?? null
  );
}

const numeric = (value: unknown): number | null => {
  if (typeof value === 'number') return Number.isFinite(value) ? value : null;
  if (typeof value !== 'string' || value.trim() === '') return null;
  const n = Number(value);
  return Number.isFinite(n) ? n : null;
};

/**
 * A portal row's value for `sortRowsBy`: figures by value (the API sends
 * money as numeric strings), dates and text as text, and nothing for an
 * empty field, so it sorts last either way.
 */
export function portalSortValue(
  row: Readonly<Record<string, unknown>>,
  field: string,
): string | number | undefined {
  const value = row[field];
  if (field === 'balance_due') return invoiceOwed(row);
  if (value === null || value === undefined || value === '') return undefined;
  return numeric(value) ?? String(value);
}
