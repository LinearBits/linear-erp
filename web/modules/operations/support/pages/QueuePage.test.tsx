// @vitest-environment happy-dom
import type { ReactNode } from 'react';
import { cleanup, fireEvent, render, screen, within } from '@testing-library/react';
import { MemoryRouter, Route, Routes, useLocation } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { DEFAULT_ERP_PREFS, updateErpPrefs } from '@erp/hooks/useErpPrefs';

const ACTIVE = 'entity:Ticket:support-queue:active';
const failing = new Set<string>();
const reloads = new Map<string, ReturnType<typeof vi.fn>>();
const reloadOf = (key: string) => {
  const existing = reloads.get(key);
  if (existing) return existing;
  const fresh = vi.fn();
  reloads.set(key, fresh);
  return fresh;
};
let answers: Record<string, unknown> = {};

vi.mock('@erp-platform/api/useErpResource', () => ({
  invalidateErpResources: vi.fn(),
  useErpResource: (key: string | null) => {
    const failed = key !== null && failing.has(key);
    return {
      data: key && !failed ? (answers[key] ?? { items: [], total: 0 }) : undefined,
      error: failed ? 'Offline' : null,
      errorStatus: null,
      loading: false,
      updatedAt: key && !failed ? Date.now() - 60_000 : null,
      reload: key ? reloadOf(key) : vi.fn(),
    };
  },
}));
vi.mock('@erp-platform/api/client', () => ({ listEntities: vi.fn() }));
vi.mock('@erp/hooks/useErpSession', () => ({
  useErpBootstrap: () => ({ data: { enabledModules: new Set(['tickets']) } }),
  useErpCan: () => () => true,
}));
vi.mock('@erp/hooks/useRefLabels', () => ({ useRefLabels: () => new Map([['u1', 'Ada']]) }));
vi.mock('@erp/components/ErpPage', () => ({
  ErpPage: ({
    title,
    actions,
    children,
  }: {
    readonly title: string;
    readonly actions?: ReactNode;
    readonly children: ReactNode;
  }) => (
    <section aria-label={title}>
      {actions}
      {children}
    </section>
  ),
}));

import QueuePage from './QueuePage';

afterEach(() => {
  cleanup();
  failing.clear();
  reloads.clear();
  answers = {};
  updateErpPrefs(() => DEFAULT_ERP_PREFS);
});

function Where() {
  const location = useLocation();
  return <output data-testid="where">{`${location.pathname}${location.search}`}</output>;
}

function renderQueue(path = '/erp/support/queue') {
  render(
    <MemoryRouter initialEntries={[path]}>
      <Routes>
        <Route path="*" element={<QueuePage />} />
      </Routes>
      <Where />
    </MemoryRouter>,
  );
}

const justNow = new Date(Date.now() - 30 * 60_000).toISOString();

function seedOpen() {
  answers[ACTIVE] = {
    items: [
      { id: 't1', subject: 'Till offline', status: 'open', priority: 'urgent', opened_at: justNow },
      {
        id: 't2',
        subject: 'Receipt reprint',
        status: 'open',
        priority: 'low',
        opened_at: justNow,
        assigned_to_id: 'u1',
      },
    ],
    total: 2,
  };
}

describe('QueuePage', () => {
  it('searches open work and clears a no-match query without losing the desk', () => {
    seedOpen();
    renderQueue('/erp/support/queue?kind=tickets');
    const search = screen.getByRole('searchbox', { name: 'Search queue' });
    fireEvent.change(search, { target: { value: ' RECEIPT ' } });
    expect(screen.queryByRole('link', { name: /Till offline/ })).toBeNull();
    expect(screen.getByRole('link', { name: /Receipt reprint/ })).toBeTruthy();
    fireEvent.change(search, { target: { value: 'unknown' } });
    expect(screen.getByText('Nothing matches this view')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Show everything open' }));
    expect(screen.getByTestId('where').textContent).toBe('/erp/support/queue?kind=tickets');
    expect(screen.getByRole('link', { name: /Till offline/ })).toBeTruthy();
  });

  it('filters the queue by assignee and restores the selection from the address', () => {
    seedOpen();
    renderQueue();
    const assigned = screen.getByRole('combobox', { name: 'Assigned to' });
    expect(within(assigned).getByRole('option', { name: 'Ada' })).toBeTruthy();
    fireEvent.change(assigned, { target: { value: 'u1' } });
    expect(screen.getByTestId('where').textContent).toContain('assignee=u1');
    expect(screen.queryByRole('link', { name: /Till offline/ })).toBeNull();
    expect(screen.getByRole('link', { name: /Receipt reprint/ })).toBeTruthy();
    fireEvent.change(assigned, { target: { value: '' } });
    expect(screen.getByRole('link', { name: /Till offline/ })).toBeTruthy();
  });

  it('shows due-soon work by stored deadline, excluding work already overdue', () => {
    const opened = new Date(Date.now() - 3.5 * 3_600_000).toISOString();
    answers[ACTIVE] = {
      items: [
        {
          id: 't1',
          subject: 'Due next',
          status: 'open',
          priority: 'low',
          opened_at: opened,
          raw_payload: { sla_policy: { resolution_hours: 4 } },
        },
        {
          id: 't2',
          subject: 'Overdue',
          status: 'open',
          priority: 'low',
          opened_at: opened,
          raw_payload: { sla_policy: { resolution_hours: 2 } },
        },
      ],
      total: 2,
    };
    renderQueue();
    fireEvent.click(screen.getByRole('button', { name: /^Due soon/ }));
    expect(screen.getByTestId('where').textContent).toContain('show=due_soon');
    expect(screen.getByRole('link', { name: /Due next/ })).toBeTruthy();
    expect(screen.queryByRole('link', { name: /Overdue/ })).toBeNull();
  });

  it('shows the open work in priority lanes with when it was read', () => {
    seedOpen();
    renderQueue();
    expect(screen.getByRole('link', { name: /Till offline/ })).toBeTruthy();
    expect(screen.getByRole('link', { name: /Receipt reprint/ })).toBeTruthy();
    expect(screen.getByRole('link', { name: 'See all urgent priority' })).toBeTruthy();
    expect(screen.getByText(/^Updated/)).toBeTruthy();
  });

  it('moves a cursor down the rows with j and opens the row with Enter', () => {
    seedOpen();
    renderQueue();
    fireEvent.keyDown(document.body, { key: 'j' });
    const first = screen.getByRole('link', { name: /Till offline/ });
    expect(first.getAttribute('data-active')).toBe('true');
    fireEvent.keyDown(document.body, { key: 'Enter' });
    expect(screen.getByTestId('where').textContent).toBe('/erp/support/ticket?id=t1');
  });

  it('offers a way back when the picked view hides every row', () => {
    seedOpen();
    renderQueue('/erp/support/queue?show=breached');
    expect(screen.getByText('Nothing matches this view')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Show everything open' }));
    expect(screen.getByTestId('where').textContent).toBe('/erp/support/queue');
    expect(screen.getByRole('link', { name: /Till offline/ })).toBeTruthy();
    expect(document.activeElement).toBe(screen.getByRole('button', { name: /^Everything open/ }));
  });

  it('links the Open tile to everything open, which is what it counts', () => {
    seedOpen();
    renderQueue('/erp/support/queue?show=unassigned');
    expect(document.querySelector('a[href*="status=open"]')).toBeNull();
    const tile = screen.getByRole('link', { name: 'Open: 2' });
    expect(tile.getAttribute('href')).toBe('/erp/support/queue');
    fireEvent.click(tile);
    expect(screen.getByTestId('where').textContent).toBe('/erp/support/queue');
    expect(screen.getByRole('link', { name: /Receipt reprint/ })).toBeTruthy();
    expect(screen.queryByRole('link', { name: 'Open: 2' })).toBeNull();
  });

  it('says the queue is clear, with the way to the desk, when nothing is open', () => {
    renderQueue();
    expect(screen.getByText('The queue is clear')).toBeTruthy();
    expect(screen.getByRole('link', { name: 'Open the support desk' }).getAttribute('href')).toBe(
      '/erp/support',
    );
  });

  it('shows a failed read as the card with a retry', () => {
    failing.add(ACTIVE);
    renderQueue();
    expect(screen.getByRole('alert').textContent).toContain('The queue could not load');
    fireEvent.click(screen.getByRole('button', { name: 'Try again' }));
    expect(reloads.get(ACTIVE)).toHaveBeenCalledTimes(1);
  });
});
