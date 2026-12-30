import { countOf, formatCount } from '@erp/kit/format';

/**
 * Which rates apply where. Rules apply in priority order (then id, as the
 * server reads them); a line is taxed by the general rules of its zone plus
 * those of its product's tax category, and a compound rule is levied on the
 * net plus the tax of the rules before it (tax service `effectiveRate`).
 */

export interface TaxZoneRow {
  readonly id: string;
  readonly name: string;
  readonly place: string;
  readonly isDefault: boolean;
}

export interface TaxRuleRow {
  readonly id: string;
  readonly name: string;
  readonly rate: number;
  readonly zoneId: string;
  readonly priority: number;
  readonly compound: boolean;
  readonly active: boolean;
  readonly category: string;
}

const text = (value: unknown): string => (typeof value === 'string' ? value.trim() : '');
const num = (value: unknown): number => {
  const n = typeof value === 'number' ? value : Number(value);
  return Number.isFinite(n) ? n : 0;
};

export function readZones(
  items: readonly Readonly<Record<string, unknown>>[] | undefined,
): TaxZoneRow[] {
  return (items ?? [])
    .filter((z) => typeof z['id'] === 'string')
    .map((z) => ({
      id: String(z['id']),
      name: text(z['name']) || 'Unnamed zone',
      place: [
        text(z['city']),
        text(z['state_code']),
        text(z['postal_code']),
        text(z['country_code']).toUpperCase(),
      ]
        .filter(Boolean)
        .join(', '),
      isDefault: z['is_default'] === true,
    }));
}

export function readRules(
  items: readonly Readonly<Record<string, unknown>>[] | undefined,
): TaxRuleRow[] {
  return (items ?? [])
    .filter((r) => typeof r['id'] === 'string')
    .map((r) => ({
      id: String(r['id']),
      name: text(r['name']) || text(r['code']) || 'Unnamed rate',
      rate: num(r['rate']),
      zoneId: text(r['tax_zone_id']),
      priority: num(r['priority']),
      compound: r['is_compound'] === true,
      active: r['is_active'] !== false,
      category: text(r['product_category']),
    }));
}

const roundRate = (v: number) => Math.round(v * 1e6) / 1e6;

/** The percent rules levy together on a net amount, and each rule's part of it. */
export function combinedRate(rules: readonly Pick<TaxRuleRow, 'rate' | 'compound'>[]): {
  readonly total: number;
  readonly shares: readonly number[];
} {
  let total = 0;
  const shares = rules.map((rule) => {
    const share = roundRate(rule.compound ? rule.rate + (total * rule.rate) / 100 : rule.rate);
    total = roundRate(total + share);
    return share;
  });
  return { total, shares };
}

/** Active positive rates of a zone that tax a line of `category` ('' = no category), in order. */
export function rulesFor(
  rules: readonly TaxRuleRow[],
  zoneId: string,
  category: string,
): TaxRuleRow[] {
  const wanted = category.trim().toLowerCase();
  // The tax service never taxes the "exempt" category, whatever the zone levies.
  if (wanted === 'exempt') return [];
  return rules
    .filter(
      (r) =>
        r.zoneId === zoneId &&
        r.active &&
        r.rate > 0 &&
        (r.category === '' || r.category.toLowerCase() === wanted),
    )
    .sort((a, b) => a.priority - b.priority || a.id.localeCompare(b.id));
}

export interface ZoneCoverage {
  readonly zone: TaxZoneRow;
  /** Every rate in the zone, in the order it applies. */
  readonly rates: readonly TaxRuleRow[];
  /** What a line without a tax category pays. */
  readonly generalRate: number;
  /** Each tax category with its own rates, and what its lines pay. */
  readonly categories: readonly { readonly category: string; readonly rate: number }[];
}

/** Zones whose name or place, or one of whose rates or tax categories, contains `query`. */
export function filterZones(
  zones: readonly ZoneCoverage[],
  query: string,
): readonly ZoneCoverage[] {
  const q = query.trim().toLowerCase();
  if (!q) return zones;
  return zones.filter(({ zone, rates }) =>
    [zone.name, zone.place, ...rates.flatMap((r) => [r.name, r.category])].some((t) =>
      t.toLowerCase().includes(q),
    ),
  );
}

export interface TaxCoverage {
  readonly zones: readonly ZoneCoverage[];
  /** Rates whose zone is not among the zones read. */
  readonly orphans: readonly TaxRuleRow[];
  readonly problems: readonly string[];
  readonly activeRates: number;
}

export function taxCoverage(
  zones: readonly TaxZoneRow[],
  rules: readonly TaxRuleRow[],
): TaxCoverage {
  const ids = new Set(zones.map((z) => z.id));
  const coverage = [...zones]
    .sort((a, b) => Number(b.isDefault) - Number(a.isDefault) || a.name.localeCompare(b.name))
    .map((zone) => {
      const rates = rules
        .filter((r) => r.zoneId === zone.id)
        .sort(
          (a, b) =>
            Number(b.active) - Number(a.active) ||
            a.priority - b.priority ||
            a.id.localeCompare(b.id),
        );
      const categories = [
        ...new Set(rates.filter((r) => r.active && r.category).map((r) => r.category)),
      ]
        .sort((a, b) => a.localeCompare(b))
        .map((category) => ({
          category,
          rate: combinedRate(rulesFor(rules, zone.id, category)).total,
        }));
      return {
        zone,
        rates,
        generalRate: combinedRate(rulesFor(rules, zone.id, '')).total,
        categories,
      };
    });
  const problems: string[] = [];
  const defaults = zones.filter((z) => z.isDefault);
  if (zones.length > 0 && defaults.length === 0) {
    problems.push(
      'No zone is the default, so the company’s own sales are not taxed. Mark one zone as the default.',
    );
  }
  if (defaults.length > 1) {
    problems.push(
      `${formatCount(defaults.length)} zones are marked default; only one taxes the company’s own sales.`,
    );
  }
  for (const c of coverage) {
    if (c.zone.isDefault && !c.rates.some((r) => r.active && r.rate > 0)) {
      problems.push(`The default zone ${c.zone.name} has no active rate, so sales carry no tax.`);
    }
  }
  const orphans = rules.filter((r) => !ids.has(r.zoneId));
  if (orphans.length > 0) {
    problems.push(
      `${countOf(orphans.length, 'rate')} ${orphans.length === 1 ? 'is' : 'are'} in a zone that no longer exists.`,
    );
  }
  return { zones: coverage, orphans, problems, activeRates: rules.filter((r) => r.active).length };
}

export interface TaxQuote {
  readonly net: number;
  readonly tax: number;
  readonly gross: number;
  readonly rate: number;
  readonly lines: readonly {
    readonly rule: TaxRuleRow;
    readonly rate: number;
    readonly tax: number;
  }[];
}

/** `value` at `decimals`, half away from zero, as the server's `money.Round` rounds it. */
function roundMoney(value: number, decimals: number): number {
  const scale = 10 ** decimals;
  const shifted = Number(`${Math.abs(value)}e${decimals}`);
  const minor = Math.round(Number.isFinite(shifted) ? shifted : Math.abs(value) * scale);
  return (Math.sign(value) * minor) / scale;
}

/**
 * Splits `total` minor units over `exact` shares: each its whole part, the
 * units left over (or short) to the largest (smallest) fractions first.
 */
function allocateMinor(total: number, exact: readonly number[]): number[] {
  const out = exact.map((v) => Math.floor(v));
  let left = total - out.reduce((a, b) => a + b, 0);
  const order = exact
    .map((v, i) => ({ i, frac: v - Math.floor(v) }))
    .sort((a, b) => (left >= 0 ? b.frac - a.frac : a.frac - b.frac) || a.i - b.i);
  for (let k = 0; left !== 0 && k < order.length; k += 1) {
    const at = order[k % order.length]!.i;
    out[at] = (out[at] ?? 0) + Math.sign(left);
    left -= Math.sign(left);
  }
  return out;
}

/**
 * The tax on an amount in a zone for a tax category, rule by rule, rounded
 * to the currency's `decimals` (2 for most; none for JPY, 3 for KWD). The tax
 * is rounded once on the combined rate, as the server levies it, and the
 * rules' lines split that figure so they add up to it.
 */
export function quoteTax(
  rules: readonly TaxRuleRow[],
  zoneId: string,
  category: string,
  amount: number,
  decimals = 2,
  included = false,
): TaxQuote {
  const applied = rulesFor(rules, zoneId, category);
  const { total, shares } = combinedRate(applied);
  const base = included ? 100 + total : 100;
  const tax = roundMoney(amount * (total / base), decimals);
  const scale = 10 ** decimals;
  const minor = allocateMinor(
    Math.round(tax * scale),
    applied.map((_, i) => amount * ((shares[i] ?? 0) / base) * scale),
  );
  const lines = applied.map((rule, i) => ({
    rule,
    rate: shares[i] ?? 0,
    tax: (minor[i] ?? 0) / scale,
  }));
  const net = included ? roundMoney(amount - tax, decimals) : amount;
  const gross = roundMoney(included ? amount : amount + tax, decimals);
  return { net, tax, gross, rate: total, lines };
}
