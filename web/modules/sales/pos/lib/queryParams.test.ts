import { describe, expect, it } from 'vitest';
import { DEFAULT_SPAN, SPAN_VALUES } from './queryParams';

describe('SPAN_VALUES', () => {
  it('accepts the historical windows, the default among them', () => {
    expect(SPAN_VALUES).toEqual(['7', '30', '90', '365', '1825']);
    expect(SPAN_VALUES).toContain(DEFAULT_SPAN);
  });
});
