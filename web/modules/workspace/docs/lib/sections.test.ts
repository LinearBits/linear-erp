import { describe, expect, it } from 'vitest';
import { DOC_GROUPS, DOC_SECTIONS, retiredDocTarget, sectionsIn } from './sections';

describe('sectionsIn', () => {
  it('lists every section once under its group, in navbar order', () => {
    expect(DOC_GROUPS.flatMap((group) => sectionsIn(group))).toEqual(DOC_SECTIONS);
    expect(DOC_SECTIONS.length).toBeGreaterThanOrEqual(6);
    for (const group of DOC_GROUPS)
      expect(sectionsIn(group).every((section) => section.group === group)).toBe(true);
  });

  it('resolves retired sections and removed stub module pages cleanly', () => {
    expect(retiredDocTarget('getting-started/intro')).toBeNull();
    expect(retiredDocTarget('linear-erp/backend/modules/test')).toBeNull();
    expect(retiredDocTarget('linear-erp/backend/modules/expenses')).toBe(
      'linear-erp/backend/modules/finance',
    );
    expect(retiredDocTarget('linear-erp/backend/modules/portal')).toBe(
      'linear-erp/backend/modules/knowledge',
    );
    expect(retiredDocTarget('linear-erp/backend/modules/finance')).toBeUndefined();
  });
});
