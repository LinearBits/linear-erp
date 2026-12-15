import { describe, expect, it } from 'vitest';
import { formatDate, profilePath, recordSheetPath, salesDocumentPath } from './format';

describe('formatDate', () => {
  it('keeps a bare day on its calendar day', () => {
    const expected = new Intl.DateTimeFormat(undefined, {
      dateStyle: 'medium',
      timeZone: 'UTC',
    }).format(new Date('2026-11-28T00:00:00Z'));
    expect(formatDate('2026-11-28')).toBe(expected);
  });

  it('formats a timestamp in the viewer’s zone', () => {
    const at = '2026-11-28T15:30:00Z';
    expect(formatDate(at)).toBe(
      new Intl.DateTimeFormat(undefined, { dateStyle: 'medium' }).format(new Date(at)),
    );
  });

  it('gives the empty mark for missing or broken values', () => {
    expect(formatDate(undefined)).toBe('—');
    expect(formatDate('')).toBe('—');
    expect(formatDate(42)).toBe('—');
    expect(formatDate('not a date')).toBe('—');
    expect(formatDate('2026-13-45')).toBe('—');
    expect(formatDate('not a date', '')).toBe('');
  });
});

describe('customer links', () => {
  it('encodes ids into the profile, document, and record-sheet paths', () => {
    expect(profilePath('a b')).toBe('/erp/customers/profile?id=a%20b');
    expect(salesDocumentPath('invoice')({ id: 'i/1' })).toBe('/erp/sales/invoice?id=i%2F1');
    expect(recordSheetPath('pos', 'sales')({ id: 's1' })).toBe('/erp/pos/sales?record=s1');
  });
});
