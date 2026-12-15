import { describe, expect, it } from 'vitest';
import { errorText, mediumDay } from './format';

describe('purchasing formatting', () => {
  it('formats the day of an ISO day or timestamp, or a placeholder', () => {
    expect(mediumDay('2026-11-24')).toContain('2026');
    expect(mediumDay('2026-11-24T18:30:00Z')).toBe(mediumDay('2026-11-24'));
    expect(mediumDay('soon')).toBe('—');
    expect(mediumDay(null)).toBe('—');
  });

  it('reads the message of a failed call', () => {
    expect(errorText(new Error('Supplier suspended'), 'Not saved')).toBe('Supplier suspended');
    expect(errorText(new Error(''), 'Not saved')).toBe('Not saved');
    expect(errorText('boom', 'Not saved')).toBe('Not saved');
  });
});
