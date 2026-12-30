import { describe, expect, it } from 'vitest';
import { buildSettingsIndex, visibleSettings, type SettingsEntry } from './settingsIndex';
import {
  groupSettings,
  matchRanges,
  normalizeText,
  scoreSetting,
  searchSettings,
  sectionsHolding,
  settingHref,
} from './settingsSearch';
import { MODULE_SETTINGS } from './settingsSchema';
import { RULE_GROUPS } from './storeRules';

const index = buildSettingsIndex();

describe('settings index', () => {
  it('lists every module setting and every store rule once', () => {
    const ids = index.map((e) => e.id);
    expect(new Set(ids).size).toBe(ids.length);
    for (const schema of MODULE_SETTINGS)
      for (const field of schema.sections.flatMap((s) => s.fields))
        expect(ids).toContain(`${schema.category}.${field.key}`);
    for (const group of RULE_GROUPS)
      for (const rule of group.sections.flatMap((s) => s.rules))
        expect(ids).toContain(`${group.category}.${rule.key}`);
  });

  it('points module settings at their configure page with a focus hint', () => {
    const sales = index.find((e) => e.id.startsWith('sales.'))!;
    expect(sales.to).toBe('/erp/settings/configure/sales');
    expect(settingHref(sales)).toBe(
      `/erp/settings/configure/sales?find=${encodeURIComponent(sales.label)}`,
    );
    const security = index.find((e) => e.page === 'Security')!;
    expect(settingHref(security)).toBe('/erp/access/security');
  });

  it('names the sections on the page that hold a found setting', () => {
    expect(sectionsHolding(index, 'Prices include tax', '/erp/settings/finance/')).toEqual([
      'fiscal-year-and-currency',
    ]);
    expect(sectionsHolding(index, 'what a TILL loads', '/erp/settings/pos')).toEqual([
      'what-a-till-loads',
    ]);
    expect(sectionsHolding(index, 'Prices include tax', '/erp/settings/pos')).toEqual([]);
    expect(sectionsHolding(index, 'No such setting', '/erp/settings/finance')).toEqual([]);
  });

  it('hides what the viewer’s apps and role do not reach', () => {
    const shown = visibleSettings(
      index,
      (codes) => codes.includes('pos'),
      (p) => p === undefined || p === 'pos:view',
    );
    expect(shown.some((e) => e.page === 'Point of sale')).toBe(true);
    expect(shown.some((e) => e.page === 'Finance')).toBe(false);
    expect(shown.some((e) => e.page === 'Security')).toBe(false);
    // Receiving needs inventory and purchasing; pos alone is not enough.
    expect(shown.some((e) => e.id.startsWith('purchasing.'))).toBe(false);
  });
});

describe('settings search', () => {
  const entry = (label: string, extra: Partial<SettingsEntry> = {}): SettingsEntry => ({
    id: label,
    label,
    section: 'Section',
    page: 'Page',
    to: '/x',
    needs: [],
    focusable: true,
    ...extra,
  });

  it('needs every word somewhere and ranks the label first', () => {
    const a = entry('Return window (days)');
    const b = entry('Blind close', { keywords: 'returns till' });
    expect(scoreSetting(a, 'return window')).toBeGreaterThan(scoreSetting(b, 'return'));
    expect(scoreSetting(a, 'return zebra')).toBe(0);
    expect(searchSettings([b, a], 'return').map((e) => e.label)).toEqual([
      'Return window (days)',
      'Blind close',
    ]);
  });

  it('finds real settings by everyday words', () => {
    const labels = (q: string) => searchSettings(index, q).map((e) => e.label);
    expect(labels('mfa')).toContain('Two-step sign-in');
    expect(labels('discount cap')[0]).toMatch(/discount cap/i);
    expect(labels('fiscal')).toContain('Fiscal year starts in');
  });

  it('normalizes accents and punctuation', () => {
    expect(normalizeText('Café — Prices (%)')).toBe('cafe prices %');
  });

  it('groups by page then section', () => {
    const groups = groupSettings([
      entry('a', { page: 'P1', section: 'S1' }),
      entry('b', { page: 'P2', section: 'S1' }),
      entry('c', { page: 'P1', section: 'S2' }),
    ]);
    expect(groups.map((g) => [g.page, g.sections.map((s) => s.title)])).toEqual([
      ['P1', ['S1', 'S2']],
      ['P2', ['S1']],
    ]);
  });

  it('marks merged match ranges', () => {
    expect(matchRanges('Return window', 'ret win')).toEqual([
      [0, 3],
      [7, 10],
    ]);
    expect(matchRanges('abc', '')).toEqual([]);
    expect(matchRanges('Café price', 'cafe')).toEqual([[0, 4]]);
    expect(matchRanges('ﬂowers', 'flow')).toEqual([[0, 3]]);
  });

  it('preserves an existing query and fragment when linking to a focused setting', () => {
    expect(settingHref(entry('Tax rate', { focusable: true, to: '/x?area=tax#panel' }))).toBe(
      '/x?area=tax&find=Tax%20rate#panel',
    );
  });
});
