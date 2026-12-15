import { describe, expect, it } from 'vitest';
import { patchParams } from './params';

describe('patchParams', () => {
  it('sets, replaces and removes keys without touching the original', () => {
    const params = new URLSearchParams('view=departments&focus=a&q=x');
    const next = patchParams(params, { focus: null, q: 'y', when: 'week' });
    expect(next.toString()).toBe('view=departments&q=y&when=week');
    expect(params.toString()).toBe('view=departments&focus=a&q=x');
  });

  it('ignores removing a key that is not there', () => {
    expect(patchParams(new URLSearchParams(''), { span: null }).toString()).toBe('');
  });
});
