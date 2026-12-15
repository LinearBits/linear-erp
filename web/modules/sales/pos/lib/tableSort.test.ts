import { describe, expect, it } from 'vitest';
import { sortValues } from './tableSort';

describe('sortValues', () => {
  it('lists each key both ways', () => {
    expect(sortValues(['day', 'sales'])).toEqual(['day', '-day', 'sales', '-sales']);
  });
});
