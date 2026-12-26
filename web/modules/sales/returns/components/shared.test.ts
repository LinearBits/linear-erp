import { describe, expect, it } from 'vitest';
import { errorText } from './shared';

describe('returns hub helpers', () => {
  it('falls back when an error has no message', () => {
    expect(errorText(new Error('Refused'), 'Failed')).toBe('Refused');
    expect(errorText('nope', 'Failed')).toBe('Failed');
  });
});
