import type { ErpRecord } from '@erp/kit/entity';
import { num, str } from '@erp/kit/supplyStock';

/**
 * Side-by-side quotation maths for one RFQ: the RFQ's lines (`items`:
 * product, variant, quantity) against each quotation's unit prices, the
 * cheapest offer per line and overall, and the fastest delivery.
 */

export interface RfqLine {
  readonly key: string;
  readonly productId: string;
  readonly variantId: string;
  readonly description: string;
  readonly quantity: number;
}

const keyOf = (productId: string, variantId: string) => `${productId}|${variantId}`;

function list(raw: unknown): Record<string, unknown>[] {
  if (Array.isArray(raw))
    return raw.filter((x) => x && typeof x === 'object') as Record<string, unknown>[];
  if (typeof raw === 'string' && raw.trim().startsWith('[')) {
    try {
      return list(JSON.parse(raw));
    } catch {
      return [];
    }
  }
  return [];
}

/** The RFQ's lines, as stored in its `items`. */
export function rfqLines(rfq: ErpRecord | null | undefined): RfqLine[] {
  return list(rfq?.['items'])
    .map((item) => {
      const productId = str(item['product_id']);
      const variantId = str(item['product_variant_id']);
      return {
        key: keyOf(productId, variantId),
        productId,
        variantId,
        description: str(item['description']),
        quantity: num(item['quantity']),
      };
    })
    .filter((line) => line.productId);
}

/** Supplier ids the RFQ was sent to (`supplier_ids`). */
export function invitedSuppliers(rfq: ErpRecord | null | undefined): string[] {
  const raw = rfq?.['supplier_ids'];
  const ids = Array.isArray(raw) ? raw : typeof raw === 'string' && raw ? safeParse(raw) : [];
  return [...new Set(ids.map((id) => str(id)).filter(Boolean))];
}

/** Invited suppliers that have not sent a quotation yet. */
export function waitingSuppliers(
  invited: readonly string[],
  quotes: readonly ErpRecord[],
): string[] {
  const quoted = new Set(quotes.map((q) => str(q['supplier_id'])));
  return invited.filter((s) => !quoted.has(s));
}

function safeParse(text: string): unknown[] {
  try {
    const parsed: unknown = JSON.parse(text);
    return Array.isArray(parsed) ? parsed : [];
  } catch {
    return [];
  }
}

/** A quotation's unit price per RFQ line key. */
export function quotePrices(quote: ErpRecord): Map<string, number> {
  const out = new Map<string, number>();
  for (const item of list(quote['items'])) {
    const productId = str(item['product_id']);
    if (!productId) continue;
    const raw = item['unit_price'];
    if (typeof raw !== 'number' && !(typeof raw === 'string' && raw.trim())) continue;
    const price = Number(raw);
    if (Number.isFinite(price) && price >= 0)
      out.set(keyOf(productId, str(item['product_variant_id'])), price);
  }
  return out;
}

export interface QuoteColumn {
  readonly id: string;
  readonly quote: ErpRecord;
  readonly prices: ReadonlyMap<string, number>;
  /** Sum of quantity × unit price over the lines it prices. */
  readonly total: number;
  /** RFQ lines it prices, out of all. */
  readonly priced: number;
  readonly leadTime: number | null;
  readonly expired: boolean;
  /** Current quotes can compete on individual lines, even when incomplete. */
  readonly current: boolean;
  /** Lines on which it is the cheapest (ties count for each). */
  readonly cheapestLines: number;
}

export interface Comparison {
  readonly lines: readonly RfqLine[];
  readonly columns: readonly QuoteColumn[];
  /** Cheapest unit price per line key. */
  readonly bestPrice: ReadonlyMap<string, number>;
  /** Quote with the lowest total among the unexpired ones pricing every line. */
  readonly cheapestId: string;
  readonly fastestId: string;
  /** What the cheapest complete quote saves against the dearest one. */
  readonly saving: number;
}

/** Quotes compared on the RFQ's lines; `today` (YYYY-MM-DD) decides which have expired. */
export function compareQuotes(
  lines: readonly RfqLine[],
  quotes: readonly ErpRecord[],
  today: string,
): Comparison {
  const bestPrice = new Map<string, number>();
  const base = quotes.map((quote) => {
    const prices = quotePrices(quote);
    const validUntil = str(quote['valid_until']).slice(0, 10);
    const expired = Boolean(validUntil) && validUntil < today;
    const current = !expired && str(quote['status']) !== 'rejected';
    let total = 0;
    let priced = 0;
    for (const line of lines) {
      const price = prices.get(line.key);
      if (price === undefined) continue;
      priced += 1;
      total += price * line.quantity;
      const best = bestPrice.get(line.key);
      if (current && (best === undefined || price < best)) bestPrice.set(line.key, price);
    }
    const lead = quote['lead_time_days'];
    // The server's total rounds each line to the currency, as the award's
    // order does; the sum here is only a fallback.
    const stated = quote['total_amount'];
    const serverTotal =
      stated === null || stated === undefined || stated === '' ? NaN : Number(stated);
    return {
      id: str(quote.id),
      quote,
      prices,
      total: Number.isFinite(serverTotal) ? serverTotal : Math.round(total * 10_000) / 10_000,
      priced,
      leadTime:
        lead !== null &&
        lead !== undefined &&
        String(lead).trim() &&
        Number.isInteger(Number(lead)) &&
        Number(lead) >= 0
          ? Number(lead)
          : null,
      expired,
      current,
    };
  });
  const columns: QuoteColumn[] = base.map((col) => ({
    ...col,
    cheapestLines: col.current
      ? lines.filter((line) => {
          const price = col.prices.get(line.key);
          return price !== undefined && price === bestPrice.get(line.key);
        }).length
      : 0,
  }));
  const complete = columns.filter(
    (c) => c.priced === lines.length && lines.length > 0 && c.current,
  );
  const byTotal = [...complete].sort((a, b) => a.total - b.total);
  const timed = complete.filter((c) => c.leadTime !== null);
  const fastest = [...timed].sort((a, b) => (a.leadTime ?? 0) - (b.leadTime ?? 0))[0];
  return {
    lines,
    columns,
    bestPrice,
    cheapestId: byTotal[0]?.id ?? '',
    fastestId: timed.length > 1 ? (fastest?.id ?? '') : '',
    saving: byTotal.length > 1 ? byTotal[byTotal.length - 1]!.total - byTotal[0]!.total : 0,
  };
}

/** The `items` a new quotation sends: a unit price for every RFQ line, or the first line missing one. */
export function quotationItems(
  lines: readonly RfqLine[],
  prices: Readonly<Record<string, string>>,
): { readonly items: Record<string, unknown>[] } | { readonly missing: string } {
  const items: Record<string, unknown>[] = [];
  for (const line of lines) {
    const raw = (prices[line.key] ?? '').trim();
    const price = Number(raw);
    if (raw === '' || !Number.isFinite(price) || price < 0) return { missing: line.key };
    items.push({
      product_id: line.productId,
      ...(line.variantId ? { product_variant_id: line.variantId } : {}),
      unit_price: price,
    });
  }
  return { items };
}
