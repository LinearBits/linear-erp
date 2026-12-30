import { currencyMinorUnits, formatDecimal } from '@erp/kit/format';
import { num, str } from '@erp/kit/supplyStock';

// Receipt lines carry no weight or volume and products have no field for
// them, so the server's by_weight and by_volume are not offered.
export const LANDED_COST_METHODS = [
  { value: 'by_value', label: 'By line value' },
  { value: 'by_quantity', label: 'By quantity' },
] as const;

export type LandedCostMethod = (typeof LANDED_COST_METHODS)[number]['value'];

export const LANDED_COST_TYPES = [
  { value: 'freight', label: 'Freight' },
  { value: 'duty', label: 'Duty' },
  { value: 'insurance', label: 'Insurance' },
  { value: 'handling', label: 'Handling' },
  { value: 'other', label: 'Other' },
] as const;

export type LandedCostType = (typeof LANDED_COST_TYPES)[number]['value'];

export interface LandedCostLineDraft {
  readonly type: LandedCostType;
  readonly description: string;
  /** As typed. */
  readonly amount: string;
}

export interface LandedCostDraft {
  readonly receiptId: string;
  readonly method: LandedCostMethod;
  /** The number of the carrier's or customs bill. */
  readonly reference: string;
  readonly lines: readonly LandedCostLineDraft[];
}

export const EMPTY_LINE: LandedCostLineDraft = { type: 'freight', description: '', amount: '' };

export interface AllocateLandedCostsPayload {
  readonly goods_receipt_id: string;
  readonly bill_reference?: string;
  readonly allocation_method: LandedCostMethod;
  readonly costs: readonly { cost_type: string; description?: string; amount: number }[];
}

function minorUnits(amount: string, decimals: number): number {
  const value = Number(amount);
  if (!Number.isFinite(value) || value <= 0) return 0;
  // Shift before rounding so a decimal half-unit such as 1.005 stays a tie.
  const [digits, exponent = '0'] = String(value).split('e');
  return Math.round(Number(`${digits}e${Number(exponent) + decimals}`));
}

/**
 * The `allocateLandedCosts` payload, or why the form cannot be sent (`line`:
 * the index in `draft.lines` of the cost whose amount is at fault). Blank
 * lines are dropped; amounts are rounded to the currency's minor unit.
 */
export function buildLandedCostPayload(
  draft: LandedCostDraft,
  decimals = 2,
): { ok: true; payload: AllocateLandedCostsPayload } | { ok: false; error: string; line?: number } {
  if (!draft.receiptId) return { ok: false, error: 'Pick the received goods receipt.' };
  if (!LANDED_COST_METHODS.some((m) => m.value === draft.method)) {
    return { ok: false, error: 'Pick how to spread the costs.' };
  }
  const lines = draft.lines.filter((l) => l.amount.trim() !== '' || l.description.trim() !== '');
  if (lines.length === 0) return { ok: false, error: 'Add at least one cost.' };
  const costs = [];
  for (const line of lines) {
    const amount = Number(line.amount);
    if (!line.amount.trim() || !Number.isFinite(amount) || amount <= 0) {
      return {
        ok: false,
        error: 'Every cost needs an amount above zero.',
        line: draft.lines.indexOf(line),
      };
    }
    const rounded = minorUnits(line.amount, decimals) / 10 ** decimals;
    if (rounded <= 0) {
      return {
        ok: false,
        error: `Amounts must be at least ${formatDecimal(10 ** -decimals, decimals)}.`,
        line: draft.lines.indexOf(line),
      };
    }
    costs.push({
      cost_type: line.type,
      ...(line.description.trim() ? { description: line.description.trim() } : {}),
      amount: rounded,
    });
  }
  if (draftTotal(lines, decimals) >= 10 ** 10)
    return { ok: false, error: 'The total must be less than 10 billion.' };
  return {
    ok: true,
    payload: {
      goods_receipt_id: draft.receiptId,
      allocation_method: draft.method,
      ...(draft.reference.trim() ? { bill_reference: draft.reference.trim() } : {}),
      costs,
    },
  };
}

export function draftTotal(lines: readonly LandedCostLineDraft[], decimals = 2): number {
  return lines.reduce((sum, line) => sum + minorUnits(line.amount, decimals), 0) / 10 ** decimals;
}

interface LandedCostAllocation {
  readonly productId: string;
  readonly variantId: string;
  readonly originalCost: number;
  readonly allocated: number;
  readonly perUnit: number;
  readonly ratio: number;
  readonly capitalized: boolean;
}

export interface LandedCostDetail {
  readonly method: string;
  readonly costs: readonly { type: string; description: string; amount: number }[];
  readonly allocations: readonly LandedCostAllocation[];
}

/** What an allocation stored (`raw_payload`) or returned: its costs and per-line shares. */
export function readLandedCostDetail(raw: unknown): LandedCostDetail {
  let value = raw;
  if (typeof value === 'string') {
    try {
      value = JSON.parse(value) as unknown;
    } catch {
      value = null;
    }
  }
  const body = (value && typeof value === 'object' ? value : {}) as Record<string, unknown>;
  const costs = Array.isArray(body['costs']) ? (body['costs'] as Record<string, unknown>[]) : [];
  const allocations = Array.isArray(body['allocations'])
    ? (body['allocations'] as Record<string, unknown>[])
    : [];
  return {
    method: str(body['method']),
    costs: costs.map((c) => ({
      type: str(c['cost_type']) || 'other',
      description: str(c['description']),
      amount: num(c['amount']),
    })),
    allocations: allocations.map((a) => ({
      productId: str(a['product_id']),
      variantId: str(a['variant_id']),
      originalCost: num(a['original_cost']),
      allocated: num(a['allocated_cost']),
      perUnit: num(a['per_unit_landed_cost']),
      ratio: num(a['allocation_ratio']),
      capitalized: a['capitalized'] === true,
    })),
  };
}

export function methodLabel(method: string): string {
  return (
    LANDED_COST_METHODS.find((m) => m.value === method)?.label ??
    (method === 'by_weight' ? 'By weight' : method === 'by_volume' ? 'By volume' : 'Unknown')
  );
}

export function costTypeLabel(type: string): string {
  return LANDED_COST_TYPES.find((t) => t.value === type)?.label ?? 'Other';
}

/** Minor-unit digits of a currency (2 when unknown). */
export const currencyDecimals = currencyMinorUnits;
