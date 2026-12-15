import { describe, expect, it } from 'vitest';
import { DEFAULT_SPAN, SPAN_VALUES } from './queryParams';

describe('SPAN_VALUES', () => {
  it('accepts the three windows only, the default among them', () => {
    expect(SPAN_VALUES).toEqual(['7', '30', '90']);
    expect(SPAN_VALUES).toContain(DEFAULT_SPAN);
  });
});
