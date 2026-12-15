/**
 * @vitest-environment happy-dom
 */
import { cleanup, render, screen } from '@testing-library/react';
import { afterEach, describe, expect, it } from 'vitest';
import { formatRelativeTimestamp, TimestampInfo } from './TimestampInfo';

afterEach(cleanup);

describe('TimestampInfo', () => {
  it('renders relative timestamp with local/UTC tooltip and optional copy button', () => {
    const iso = '2026-12-14T12:00:00.000Z';
    render(<TimestampInfo value={iso} displayAs="absolute" copyable />);
    const timeEl = document.querySelector('time');
    expect(timeEl?.getAttribute('dateTime')).toBe(iso);
    expect(timeEl?.getAttribute('title')).toContain(`UTC: ${iso}`);
    expect(screen.getByRole('button', { name: 'Copy ISO timestamp' })).toBeTruthy();
  });

  it('formats near-now timestamps as just now and invalid values as em-dash', () => {
    const now = Date.now();
    expect(formatRelativeTimestamp(new Date(now - 2000), now)).toBe('just now');
    render(<TimestampInfo value="not-a-date" />);
    expect(screen.getByText('—')).toBeTruthy();
  });
});
