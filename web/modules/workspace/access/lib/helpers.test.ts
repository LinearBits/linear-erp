import { describe, expect, it } from 'vitest';
import type { ErpRecord } from '@erp/kit/entity';
import { distinctField, filterCompanies, companyPlace } from './companies';
import { countOf, formatDate } from '@erp/kit/format';
import type { ApiKey } from '../api';
import { sortApiKeys } from './apiKeySort';
import {
  dayOf,
  deviceLabel,
  endOfDay,
  errorText,
  formatDateTime,
  formatDay,
  hostOf,
} from './format';
import { indexGrants } from './permissionMatrix';
import { areaCount, filterTemplates, templateCategories, type RoleTemplate } from './roleTemplates';

describe('format helpers', () => {
  it('shows a dash, or the given fallback, for a missing or unreadable date', () => {
    expect(formatDay('')).toBe('—');
    expect(formatDay(undefined, 'Never')).toBe('Never');
    expect(formatDay('not a date', 'Never')).toBe('Never');
    expect(formatDay('2026-03-12T10:00:00Z')).not.toBe('—');
  });

  it('keeps a calendar day on its own day in every time zone', () => {
    expect(formatDay('2026-03-12')).toBe(formatDate('2026-03-12'));
    expect(formatDay('2026-03-12')).toMatch(/12/);
    expect(formatDateTime('2026-03-12')).toMatch(/12/);
    expect(formatDateTime('', { empty: 'Never' })).toBe('Never');
    expect(formatDateTime('2026-03-12T10:00:05Z', { seconds: true })).toMatch(/:05\b/);
    expect(formatDateTime('2026-03-12', { seconds: true })).toBe(formatDate('2026-03-12'));
  });

  it('round-trips a picked day through the end-of-day timestamp', () => {
    expect(dayOf(endOfDay('2026-07-04'))).toBe('2026-07-04');
    expect(dayOf('')).toBe('');
    expect(dayOf('nope')).toBe('');
    expect(dayOf('2026-07-04')).toBe('2026-07-04');
  });

  it('names the host of an address, or keeps what is not a URL', () => {
    expect(hostOf('https://hooks.example.com/in?x=1')).toBe('hooks.example.com');
    expect(hostOf('not a url')).toBe('not a url');
  });

  it('reads a thrown error, falling back when it has no message', () => {
    expect(errorText(new Error('Nope'), 'Fallback')).toBe('Nope');
    expect(errorText(new Error(''), 'Fallback')).toBe('Fallback');
    expect(errorText('boom', 'Fallback')).toBe('Fallback');
  });

  it('describes a device from whatever parts it has', () => {
    expect(deviceLabel({ browser: 'Chrome', os: 'macOS', device_type: 'desktop' })).toBe(
      'Chrome · macOS · Desktop',
    );
    expect(deviceLabel({ browser: ' ', os: '' })).toBe('Unknown device');
  });

  it('pairs a count with its noun', () => {
    expect(countOf(1, 'person', 'people')).toBe('1 person');
    expect(countOf(3, 'person', 'people')).toBe('3 people');
  });
});

describe('company directory', () => {
  const companies: ErpRecord[] = [
    { id: 'a', name: 'Acme', city: 'Lisbon', country: 'Portugal', currency: 'EUR' },
    { id: 'b', name: 'Bolt', tax_id: 'PT-99', currency: 'EUR', is_active: false },
    { id: 'c', name: 'Cove', legal_name: 'Cove Ltd', currency: 'GBP' },
  ];

  it('filters by status and searches names, places and tax IDs', () => {
    expect(filterCompanies(companies, '', 'active').map((c) => c.id)).toEqual(['a', 'c']);
    expect(filterCompanies(companies, '', 'inactive').map((c) => c.id)).toEqual(['b']);
    expect(filterCompanies(companies, 'lisbon', 'all').map((c) => c.id)).toEqual(['a']);
    expect(filterCompanies(companies, 'pt-99', 'all').map((c) => c.id)).toEqual(['b']);
    expect(filterCompanies(companies, 'cove ltd', 'active').map((c) => c.id)).toEqual(['c']);
  });

  it('lists distinct values once and joins a place', () => {
    expect(distinctField(companies, 'currency')).toEqual(['EUR', 'GBP']);
    expect(companyPlace(companies[0]!)).toBe('Lisbon, Portugal');
  });
});

describe('role templates', () => {
  const template = (over: Partial<RoleTemplate>): RoleTemplate => ({
    id: 't',
    name: 'Template',
    description: '',
    category: 'general',
    baseRole: 'cashier',
    system: true,
    usage: 0,
    raw: null,
    index: indexGrants([]),
    ...over,
  });
  const all = [
    template({ id: 'a', name: 'Shift lead', category: 'retail' }),
    template({ id: 'b', name: 'Bookkeeper', category: 'finance', description: 'Ledgers' }),
    template({ id: 'c', name: 'Stock clerk', category: 'retail' }),
  ];

  it('matches every word across name, description and category', () => {
    expect(filterTemplates(all, 'retail clerk', '').map((t) => t.id)).toEqual(['c']);
    expect(filterTemplates(all, 'ledgers', '').map((t) => t.id)).toEqual(['b']);
    expect(filterTemplates(all, '', 'retail').map((t) => t.id)).toEqual(['a', 'c']);
  });

  it('counts templates per category, alphabetically', () => {
    expect(templateCategories(all)).toEqual([
      ['finance', 1],
      ['retail', 2],
    ]);
  });

  it('counts areas without the whole-workspace grant', () => {
    const index = indexGrants([
      { resource: '*', actions: ['view'] },
      { resource: 'invoices', actions: ['view'] },
    ]);
    expect(areaCount(index)).toBe(1);
  });
});

describe('sortApiKeys', () => {
  const key = (id: string, name: string, lastUsedAt: string, expiresAt = ''): ApiKey => ({
    id,
    name,
    prefix: id,
    scopes: [],
    createdAt: '',
    lastUsedAt,
    expiresAt,
  });
  const keys = [
    key('a', 'Website', '2026-11-02T00:00:00Z'),
    key('b', 'Importer', ''),
    key('c', 'Till', '2026-11-20T00:00:00Z', '2027-01-01'),
  ];
  const ids = (list: readonly ApiKey[]) => list.map((k) => k.id).join('');

  it('keeps the server order without a sort', () => {
    expect(sortApiKeys(keys, '')).toBe(keys);
  });

  it('sorts by name or date, with never-used keys last either way', () => {
    expect(ids(sortApiKeys(keys, 'name'))).toBe('bca');
    expect(ids(sortApiKeys(keys, 'used'))).toBe('acb');
    expect(ids(sortApiKeys(keys, '-used'))).toBe('cab');
    expect(ids(sortApiKeys(keys, '-expires'))).toBe('cab');
  });
});
