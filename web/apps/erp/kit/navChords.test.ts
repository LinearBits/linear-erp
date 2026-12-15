import { describe, expect, it } from 'vitest';
import { availableNavChords, ERP_NAV_CHORDS, resolveNavChord } from './navChords';

describe('navChords', () => {
  it('filters module-bound chords by visible modules while preserving home and apps', () => {
    const subset = availableNavChords(new Set(['sales', 'finance']));
    expect(subset.map((c) => c.key)).toEqual(['h', 'a', 's', 'f']);
    expect(resolveNavChord('S', subset)?.href).toBe('/erp/sales');
    expect(resolveNavChord('i', subset)).toBeNull();
  });

  it('returns all chords when no module filter is provided', () => {
    expect(availableNavChords(null)).toHaveLength(ERP_NAV_CHORDS.length);
  });
});
