import { describe, expect, it } from 'vitest';
import { DOC_GROUPS, DOC_SECTIONS, sectionsIn } from './sections';

describe('sectionsIn', () => {
  it('lists every section once under its group, in navbar order', () => {
    expect(DOC_GROUPS.flatMap((group) => sectionsIn(group))).toEqual(DOC_SECTIONS);
    for (const group of DOC_GROUPS)
      expect(sectionsIn(group).every((section) => section.group === group)).toBe(true);
  });
});
