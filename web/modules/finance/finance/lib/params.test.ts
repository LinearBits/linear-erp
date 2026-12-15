import { describe, expect, it } from 'vitest';
import { patchParams } from './params';

describe('patchParams', () => {
  it('sets non-empty values and keeps the other keys', () => {
    const next = patchParams(new URLSearchParams('from=2026-01-01&q=acme'), { q: 'globex' });
    expect(next.toString()).toBe('from=2026-01-01&q=globex');
  });

  it('removes keys given an empty value', () => {
    const next = patchParams(new URLSearchParams('view=items&party=p1&q=x'), {
      view: '',
      party: '',
    });
    expect(next.toString()).toBe('q=x');
  });

  it('does not change the params it was given', () => {
    const current = new URLSearchParams('a=1');
    patchParams(current, { a: '', b: '2' });
    expect(current.toString()).toBe('a=1');
  });
});
