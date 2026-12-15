/**
 * @vitest-environment happy-dom
 */
import { cleanup, render, screen } from '@testing-library/react';
import { afterEach, describe, expect, it } from 'vitest';
import { bucketLogVolume, LogsBarChart } from './LogsBarChart';

afterEach(cleanup);

describe('LogsBarChart', () => {
  it('renders empty state when all buckets are zero and renders bars when populated', () => {
    const { rerender } = render(<LogsBarChart data={[]} />);
    expect(screen.getByText('No log activity')).toBeTruthy();

    const buckets = bucketLogVolume(
      [
        { at: '2026-12-14T10:00:00Z', ok: true },
        { at: '2026-12-14T10:05:00Z', ok: false },
        { at: '2026-12-14T10:10:00Z', ok: true },
      ],
      (r) => r.at,
      (r) => !r.ok,
      4,
    );
    rerender(<LogsBarChart data={buckets} title="Delivery volume" />);
    expect(screen.getByText('Delivery volume')).toBeTruthy();
    expect(screen.getByText(/max /i)).toBeTruthy();
  });
});
