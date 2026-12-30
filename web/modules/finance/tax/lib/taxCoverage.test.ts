import { describe, expect, it } from 'vitest';
import {
  combinedRate,
  filterZones,
  quoteTax,
  readRules,
  readZones,
  rulesFor,
  taxCoverage,
} from './taxCoverage';

const ZONES = readZones([
  { id: 'eg', name: 'Egypt', country_code: 'eg', is_default: true },
  { id: 'cairo', name: 'Cairo', city: 'Cairo', state_code: 'C', country_code: 'EG' },
  { id: 'empty', name: 'Free zone' },
]);

const RULES = readRules([
  { id: 'vat', name: 'VAT 14%', rate: 14, tax_zone_id: 'eg', priority: 0 },
  { id: 'levy', name: 'Levy 10%', rate: '10', tax_zone_id: 'eg', priority: 1, is_compound: true },
  {
    id: 'tobacco',
    name: 'Tobacco 50%',
    rate: 50,
    tax_zone_id: 'eg',
    priority: 2,
    product_category: 'Tobacco',
  },
  { id: 'old', name: 'Old rate', rate: 5, tax_zone_id: 'eg', is_active: false },
  { id: 'city', name: 'City 2%', rate: 2, tax_zone_id: 'cairo' },
  { id: 'lost', name: 'Lost', rate: 3, tax_zone_id: 'gone' },
]);

describe('tax coverage', () => {
  it('reads zones and rules with their place and flags', () => {
    expect(ZONES[1]?.place).toBe('Cairo, C, EG');
    expect(ZONES[0]?.place).toBe('EG');
    expect(RULES[1]).toMatchObject({ rate: 10, compound: true, active: true });
    expect(RULES[3]?.active).toBe(false);
  });

  it('levies a compound rate on the net plus the tax before it', () => {
    expect(
      combinedRate([
        { rate: 14, compound: false },
        { rate: 10, compound: true },
      ]),
    ).toEqual({
      total: 25.4,
      shares: [14, 11.4],
    });
    expect(
      combinedRate([
        { rate: 5, compound: false },
        { rate: 5, compound: false },
      ]).total,
    ).toBe(10);
  });

  it('applies the general rates plus the category’s own, by priority', () => {
    expect(rulesFor(RULES, 'eg', '').map((r) => r.id)).toEqual(['vat', 'levy']);
    expect(rulesFor(RULES, 'eg', 'tobacco').map((r) => r.id)).toEqual(['vat', 'levy', 'tobacco']);
  });

  it('summarizes each zone and flags what is wrong', () => {
    const coverage = taxCoverage(ZONES, RULES);
    expect(coverage.zones.map((z) => z.zone.id)).toEqual(['eg', 'cairo', 'empty']);
    const eg = coverage.zones[0]!;
    expect(eg.generalRate).toBe(25.4);
    expect(eg.categories).toEqual([{ category: 'Tobacco', rate: 75.4 }]);
    expect(eg.rates.map((r) => r.id)).toEqual(['vat', 'levy', 'tobacco', 'old']);
    expect(coverage.zones[2]?.generalRate).toBe(0);
    expect(coverage.orphans.map((r) => r.id)).toEqual(['lost']);
    expect(coverage.activeRates).toBe(5);
    expect(coverage.problems).toEqual(['1 rate is in a zone that no longer exists.']);
    expect(taxCoverage(ZONES.slice(1), []).problems[0]).toContain('No zone is the default');
    expect(taxCoverage(ZONES.slice(0, 1), []).problems[0]).toContain('has no active rate');
    expect(
      taxCoverage(
        readZones([
          { id: 'a', name: 'A', is_default: true },
          { id: 'b', name: 'B', is_default: true },
        ]),
        readRules([
          { id: 'ra', name: 'RA', rate: 5, tax_zone_id: 'a' },
          { id: 'rb', name: 'RB', rate: 5, tax_zone_id: 'b' },
          { id: 'x', name: 'X', rate: 1, tax_zone_id: 'gone' },
          { id: 'y', name: 'Y', rate: 1, tax_zone_id: 'gone' },
        ]),
      ).problems,
    ).toEqual([
      '2 zones are marked default; only one taxes the company’s own sales.',
      '2 rates are in a zone that no longer exists.',
    ]);
  });

  it('quotes the tax on a net amount rule by rule', () => {
    const quote = quoteTax(RULES, 'eg', '', 200);
    expect(quote).toMatchObject({ net: 200, tax: 50.8, gross: 250.8, rate: 25.4 });
    expect(quote.lines.map((l) => [l.rule.id, l.tax])).toEqual([
      ['vat', 28],
      ['levy', 22.8],
    ]);
    expect(quoteTax(RULES, 'empty', '', 100).tax).toBe(0);
  });

  it('backs tax out of a gross amount at the combined rate and splits it across rules', () => {
    const quote = quoteTax(RULES, 'eg', '', 250.8, 2, true);
    expect(quote).toMatchObject({ net: 200, tax: 50.8, gross: 250.8, rate: 25.4 });
    expect(quote.lines.map((l) => l.tax)).toEqual([28, 22.8]);
    expect(quoteTax(RULES, 'eg', 'exempt', 123, 0, true)).toMatchObject({
      gross: 123,
      net: 123,
      tax: 0,
    });
    expect(quoteTax(RULES, 'eg', '', 1.26, 3, true)).toMatchObject({
      gross: 1.26,
      net: 1.005,
      tax: 0.255,
    });
  });

  it('rounds a quote to the currency’s decimals, half away from zero', () => {
    const yen = quoteTax(RULES, 'eg', '', 1005, 0);
    expect(yen).toMatchObject({ tax: 255, gross: 1260 });
    // The lines split the tax rounded once (141 + 114 = 255), never 141 + 115 = 256.
    expect(yen.lines.map((l) => l.tax)).toEqual([141, 114]);
    const dinar = quoteTax(RULES, 'eg', '', 1.005, 3);
    expect(dinar).toMatchObject({ tax: 0.255, gross: 1.26 });
    expect(dinar.lines.map((l) => l.tax)).toEqual([0.141, 0.114]);
    expect(quoteTax(RULES, 'eg', '', 1.005).tax).toBe(0.26);
  });

  it('splits the tax over the rules so the lines add up to it', () => {
    const three = readRules(
      ['a', 'b', 'c'].map((id) => ({ id, name: id, rate: 5, tax_zone_id: 'z', priority: 0 })),
    );
    const quote = quoteTax(three, 'z', '', 10.25);
    expect(quote.tax).toBe(1.54);
    expect(quote.lines.map((l) => l.tax)).toEqual([0.52, 0.51, 0.51]);
    const sum = quote.lines.reduce((s, l) => s + Math.round(l.tax * 100), 0);
    expect(sum).toBe(154);
  });

  it('charges no tax on the exempt category, as the tax service does', () => {
    expect(rulesFor(RULES, 'eg', ' Exempt ')).toEqual([]);
    expect(quoteTax(RULES, 'eg', 'exempt', 200)).toMatchObject({ tax: 0, gross: 200, rate: 0 });
  });

  it('finds zones by name, place, rate, or tax category', () => {
    const { zones } = taxCoverage(ZONES, RULES);
    const names = (query: string) => filterZones(zones, query).map((z) => z.zone.name);
    expect(names('')).toHaveLength(3);
    expect(names('free')).toEqual(['Free zone']);
    expect(names(' city 2')).toEqual(['Cairo']);
    expect(names('tobacco')).toEqual(['Egypt']);
    expect(names('EG')).toEqual(['Egypt', 'Cairo']);
    expect(names('nowhere')).toEqual([]);
  });
});
