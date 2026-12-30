/**
 * @vitest-environment happy-dom
 */
import { act, cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';

const reload = vi.fn();
let mockAccount: string | null = 'operator-a';
vi.mock('@/platform/session/useAccountSession', () => ({
  useAccountSession: () => ({ accountId: mockAccount }),
}));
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
  mockAccount = 'operator-a';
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
  it('keeps source counts and field searches within the selected tenant', () => {
    mockRows = [
      {
        id: 'user-event',
        tenant_id: 'one',
        user_id: 'needle',
        created_at: '2026-12-30T00:00:00Z',
        action: 'posted',
      },
      {
        id: 'system-event',
        tenant_id: 'one',
        created_at: '2026-12-30T01:00:00Z',
        action: 'permission_denied',
      },
      {
        id: 'other-tenant',
        tenant_id: 'two',
        user_id: 'needle',
        created_at: '2026-12-30T02:00:00Z',
        action: 'hidden',
      },
    ];
    render(<PlatformLogsTab tenantId="one" />);
    expect(screen.getByText('2 of 2 loaded events')).toBeTruthy();
    expect(
      screen
        .getAllByRole('listitem')
        .some((item) => item.getAttribute('title')?.includes('1 warn')),
    ).toBe(true);
    fireEvent.change(screen.getByRole('searchbox'), { target: { value: 'needle' } });
    fireEvent.change(screen.getByRole('combobox', { name: 'Search field' }), {
      target: { value: 'actor' },
    });
    expect(screen.getByRole('button', { name: /Inspect posted/ })).toBeTruthy();
    expect(
      screen.queryByRole('button', { name: /Inspect permission_denied|Inspect hidden/ }),
    ).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: /System activity/ }));
    expect(screen.getByText('No matching log events')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Reset filter' }));
    expect(screen.getByText('2 of 2 loaded events')).toBeTruthy();
  });

  it('reopens saved filters and isolates them by operator and tenant', () => {
    const ui = render(<PlatformLogsTab tenantId="north" />);
    fireEvent.click(screen.getByRole('button', { name: /User activity/ }));
    fireEvent.change(screen.getByRole('combobox', { name: 'Search field' }), {
      target: { value: 'action' },
    });
    fireEvent.change(screen.getByRole('searchbox'), { target: { value: 'invoice' } });
    fireEvent.click(screen.getByRole('button', { name: '1h' }));
    fireEvent.click(screen.getByRole('button', { name: 'Save current view' }));
    const saved = /Action · invoice · User activity · 1h/;
    expect(screen.getByRole('button', { name: saved })).toBeTruthy();
    ui.rerender(<PlatformLogsTab tenantId="south" />);
    expect(screen.queryByRole('button', { name: saved })).toBeNull();
    mockAccount = 'operator-b';
    ui.rerender(<PlatformLogsTab tenantId="north" />);
    expect(screen.queryByRole('button', { name: saved })).toBeNull();
    mockAccount = 'operator-a';
    ui.rerender(<PlatformLogsTab tenantId="north" />);
    fireEvent.click(screen.getByRole('button', { name: saved }));
    expect((screen.getByRole('searchbox') as HTMLInputElement).value).toBe('invoice');
    expect(screen.getByRole('button', { name: '1h' }).getAttribute('aria-pressed')).toBe('true');
    fireEvent.click(screen.getByRole('button', { name: 'Remove saved view' }));
    expect(screen.queryByRole('button', { name: saved })).toBeNull();
  });

  it('reports a refused browser write without claiming the filter was saved', () => {
    render(<PlatformLogsTab tenantId="quota-check" />);
    fireEvent.change(screen.getByRole('searchbox'), { target: { value: 'invoice' } });
    const write = vi.spyOn(window.localStorage, 'setItem').mockImplementation(() => {
      throw new DOMException('Storage full', 'QuotaExceededError');
    });
    try {
      fireEvent.click(screen.getByRole('button', { name: 'Save current view' }));
      expect(screen.getByRole('alert').textContent).toMatch(/could not update saved views/i);
      expect(screen.queryByRole('button', { name: 'Remove saved view' })).toBeNull();
    } finally {
      write.mockRestore();
    }
  });

  it('filters intervals using native keyboard-operable endpoint controls', () => {
    mockRows = [
      { id: 'early', created_at: '2026-12-30T00:00:00Z', action: 'first' },
      { id: 'late', created_at: '2026-12-30T12:00:00Z', action: 'last' },
    ];
    render(<PlatformLogsTab />);
    fireEvent.click(screen.getByText('Choose timeline range'));
    const first = screen.getByLabelText('First interval') as HTMLSelectElement;
    fireEvent.change(screen.getByLabelText('Last interval'), { target: { value: first.value } });
    fireEvent.click(screen.getByRole('button', { name: 'Apply range' }));
    expect(screen.getByRole('button', { name: /Inspect first/ })).toBeTruthy();
    expect(screen.queryByRole('button', { name: /Inspect last/ })).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: 'Show full window' }));
    expect(screen.getByRole('button', { name: /Inspect last/ })).toBeTruthy();
  });
});
