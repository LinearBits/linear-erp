import { formatQuantity } from '@erp/kit/format';

/**
 * Units sold by weight, volume, or length. The cart keeps the quantity in the
 * product's own unit (0.25 for a quarter kilo of a product priced per kg), as
 * the server prices and stocks it; the till says and types a small amount in
 * the unit people use for it (250 g).
 */
export type MeasuredUnitId = 'kg' | 'g' | 'l' | 'ml' | 'lb' | 'oz' | 'm';

export interface MeasuredUnit {
  readonly id: MeasuredUnitId;
  /** The unit small amounts are said and typed in, and how many of it make one. */
  readonly small: { readonly label: string; readonly per: number } | null;
  /** One-tap amounts, in this unit. */
  readonly presets: readonly number[];
}

const BULK = [0.05, 0.1, 0.125, 0.25, 0.5, 1] as const;
const UNITS: Readonly<Record<MeasuredUnitId, MeasuredUnit>> = {
  kg: { id: 'kg', small: { label: 'g', per: 1000 }, presets: BULK },
  l: { id: 'l', small: { label: 'ml', per: 1000 }, presets: BULK },
  g: { id: 'g', small: null, presets: [10, 25, 50, 100, 250, 500] },
  ml: { id: 'ml', small: null, presets: [50, 100, 250, 330, 500, 1000] },
  lb: { id: 'lb', small: null, presets: [0.25, 0.5, 0.75, 1, 1.5, 2] },
  oz: { id: 'oz', small: null, presets: [1, 2, 4, 8, 12, 16] },
  m: { id: 'm', small: { label: 'cm', per: 100 }, presets: [0.25, 0.5, 1, 1.5, 2, 3] },
};

const ALIASES: Readonly<Record<string, MeasuredUnitId>> = {
  kgs: 'kg',
  kilo: 'kg',
  kilos: 'kg',
  kilogram: 'kg',
  kilograms: 'kg',
  كجم: 'kg',
  كيلو: 'kg',
  gm: 'g',
  gms: 'g',
  gram: 'g',
  grams: 'g',
  جرام: 'g',
  جم: 'g',
  liter: 'l',
  liters: 'l',
  litre: 'l',
  litres: 'l',
  لتر: 'l',
  milliliter: 'ml',
  millilitre: 'ml',
  lbs: 'lb',
  pound: 'lb',
  pounds: 'lb',
  ounce: 'oz',
  ounces: 'oz',
  meter: 'm',
  meters: 'm',
  metre: 'm',
  metres: 'm',
  متر: 'm',
};

/** The measured unit a product's `unit_of_measure` names; null for one sold by the piece. */
export function measuredUnit(raw: unknown): MeasuredUnit | null {
  if (typeof raw !== 'string') return null;
  const key = raw.trim().toLowerCase().replace(/\.$/, '');
  const id = ALIASES[key] ?? (key as MeasuredUnitId);
  return Object.hasOwn(UNITS, id) ? UNITS[id] : null;
}

const KG_PER: Partial<Record<MeasuredUnitId, number>> = {
  g: 0.001,
  lb: 0.45359237,
  oz: 0.028349523125,
};

/** Kilograms (what a scale label says) in the unit the product is priced in. */
export const kgIn = (unit: MeasuredUnit | null, kg: number) =>
  roundMeasure(kg / ((unit && KG_PER[unit.id]) ?? 1));

/** Rounds to what the cart keeps: thousandths of the unit. */
export const roundMeasure = (quantity: number) => Math.round(quantity * 1000) / 1000;

/** "250 g", "1.25 kg": less than one is said in the small unit. */
export function formatMeasure(quantity: number, unit: MeasuredUnit): string {
  if (unit.small && quantity < 1) {
    return `${formatQuantity(Math.round(quantity * unit.small.per * 100) / 100)} ${unit.small.label}`;
  }
  return `${formatQuantity(quantity)} ${unit.id}`;
}

/** How a line's quantity reads: its weight for a weighed line, else the plain count. */
export function lineQuantityLabel(line: {
  readonly quantity: number;
  readonly unit?: string | undefined;
}): string {
  const unit = measuredUnit(line.unit);
  return unit ? formatMeasure(line.quantity, unit) : formatQuantity(line.quantity);
}

/** How much of each product is on the order, across its lines, as the tiles show it. */
export function quantitiesByProduct(
  lines: readonly {
    readonly productId: string;
    readonly quantity: number;
    readonly unit?: string | undefined;
    readonly giftCard?: unknown;
  }[],
): ReadonlyMap<string, string> {
  const sums = new Map<string, { quantity: number; unit?: string | undefined }>();
  for (const { productId, quantity, unit, giftCard } of lines) {
    if (giftCard) continue;
    sums.set(productId, { quantity: (sums.get(productId)?.quantity ?? 0) + quantity, unit });
  }
  return new Map([...sums].map(([id, sum]) => [id, lineQuantityLabel(sum)]));
}

/** Whether the order holds more of a product, or of one of its variants, than was last in stock. */
export function sellsPastStock<
  T extends {
    readonly productId: string;
    readonly variantId?: string | undefined;
    readonly quantity: number;
    readonly giftCard?: unknown;
  },
>(lines: readonly T[], stockOf: (line: T) => number | undefined): boolean {
  const wanted = new Map<string, number>();
  return lines.some((line) => {
    if (line.giftCard) return false;
    const key = `${line.productId}:${line.variantId ?? ''}`;
    const quantity = (wanted.get(key) ?? 0) + line.quantity;
    wanted.set(key, quantity);
    return quantity > (stockOf(line) ?? Infinity);
  });
}

/** The quantity `amount` buys at `unitPrice`; 0 when the price gives no answer. */
export function quantityWorth(amount: number, unitPrice: number | undefined): number {
  if (!(amount > 0) || unitPrice === undefined || !(unitPrice > 0)) return 0;
  return roundMeasure(amount / unitPrice);
}
