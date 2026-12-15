import { describe, expect, it } from 'vitest';
import { sectionDocs, sectionNodes } from './catalogIndex';
import { DEFAULT_DOC_ID } from './sections';

describe('section order', () => {
  it('walks a section in sidebar order and builds it once', () => {
    const order = sectionDocs('linear-erp');
    expect(order[0]).toBe(DEFAULT_DOC_ID);
    expect(order).toContain('linear-erp/backend/architecture');
    expect(sectionDocs('linear-erp')).toBe(order);
    expect(sectionNodes('linear-erp')).toBe(sectionNodes('linear-erp'));
  });

  it('is empty for an unknown section', () => {
    expect(sectionDocs('no-such-section')).toEqual([]);
    expect(sectionNodes('no-such-section')).toEqual([]);
  });
});
