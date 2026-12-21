/**
 * @vitest-environment happy-dom
 */
import { act, cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';

const reload = vi.fn();
let mockRows: {
  id: string;
  created_at: string;
  action: string;
  entity_name?: string;
  entity_id?: string;
  actor_email?: string;
  tenant_id?: string;
  user_id?: string;
}[] = [];

vi.mock('./api/useErpResource', () => ({
  // A new resource object on every render, as the real hook returns.
  useErpResource: () => ({
    data: mockRows,
    loading: false,
    error: null,
    errorStatus: null,
    reload,
  }),
}));

import { PlatformLogsTab } from './PlatformLogsTab';

afterEach(() => {
  mockRows = [];
  reload.mockClear();
  cleanup();
  vi.useRealTimers();
});

describe('PlatformLogsTab', () => {
  it('keeps polling every 5s while the filter is being typed in', () => {
    vi.useFakeTimers();
    render(<PlatformLogsTab />);
    fireEvent.click(screen.getByRole('button', { name: /auto-tail/i }));
    const filter = screen.getByPlaceholderText(/filter action/i);
    for (const text of ['s', 'si', 'sig', 'sign']) {
      act(() => {
        vi.advanceTimersByTime(2_000);
      });
      fireEvent.change(filter, { target: { value: text } });
    }
    expect(reload).toHaveBeenCalledTimes(1);
  });

  it('filters by multi-hour timeline bucket without collapsing the chart and resets cleanly', () => {
    const base = new Date('2026-12-18T00:00:00.000Z').getTime();
    mockRows = [
      { id: 'e1', created_at: new Date(base).toISOString(), action: 'tenant.create' },
      {
        id: 'e2',
        created_at: new Date(base + 2 * 3_600_000).toISOString(),
        action: 'tenant.update',
      },
      {
        id: 'e3',
        created_at: new Date(base + 12 * 3_600_000).toISOString(),
        action: 'role.revoke',
      },
      {
        id: 'e4',
        created_at: new Date(base + 24 * 3_600_000).toISOString(),
        action: 'user.delete',
      },
    ];
    render(<PlatformLogsTab />);

    const buckets = screen.getAllByRole('listitem');
    expect(buckets).toHaveLength(4);

    // Drag-select only bucket 0 (spans 0h..6h — wider than the old 60s bug).
    fireEvent.pointerDown(buckets[0]!);
    fireEvent.pointerUp(buckets[0]!);

    // Both events inside [0h, 6h) remain visible; later events are filtered out.
    expect(screen.getByRole('button', { name: /Inspect tenant\.create e1/ })).toBeTruthy();
    expect(screen.getByRole('button', { name: /Inspect tenant\.update e2/ })).toBeTruthy();
    expect(screen.queryByRole('button', { name: /Inspect role\.revoke e3/ })).toBeNull();
    expect(screen.queryByRole('button', { name: /Inspect user\.delete e4/ })).toBeNull();

    // Timeline keeps all 4 buckets so the user can re-drag or compare.
    expect(screen.getAllByRole('listitem')).toHaveLength(4);

    // Empty bucket shows clear range copy and reset button restores all events.
    fireEvent.pointerDown(screen.getAllByRole('listitem')[1]!);
    fireEvent.pointerUp(screen.getAllByRole('listitem')[1]!);
    expect(screen.getByText('No log events fall inside the selected time range.')).toBeTruthy();

    fireEvent.click(screen.getByRole('button', { name: 'Show full window' }));
    expect(screen.getByRole('button', { name: /Inspect user\.delete e4/ })).toBeTruthy();
  });
});
