// @vitest-environment happy-dom
import type { ReactNode } from 'react';
import { cleanup, fireEvent, render, screen } from '@testing-library/react';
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
vi.mock('@erp/hooks/useRefLabels', () => ({ useRefLabels: () => new Map() }));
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
