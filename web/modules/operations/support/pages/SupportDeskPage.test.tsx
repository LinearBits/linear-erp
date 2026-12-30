// @vitest-environment happy-dom
import type { ReactNode } from 'react';
import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { MemoryRouter, useLocation } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { DEFAULT_ERP_PREFS, updateErpPrefs } from '@erp/hooks/useErpPrefs';

const ACTIVE = 'entity:Ticket:desk:active';
const DONE = 'entity:Ticket:desk:done';
const failing = new Set<string>();
const denied = new Set<string>();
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
      updatedAt: key && !failed ? Date.now() - 120_000 : null,
      reload: key ? reloadOf(key) : vi.fn(),
    };
  },
}));
vi.mock('@erp-platform/api/client', () => ({
  callErpFunction: vi.fn(),
  listEntities: vi.fn(),
}));
vi.mock('@erp/hooks/useErpSession', () => ({
  useErpBootstrap: () => ({ data: { enabledModules: new Set(['tickets', 'support']) } }),
  useErpCan: () => (permission: string) => !denied.has(permission),
  useErpCurrency: () => 'USD',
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

import SupportDeskPage from './SupportDeskPage';

afterEach(() => {
  cleanup();
  failing.clear();
  denied.clear();
  reloads.clear();
  answers = {};
  updateErpPrefs(() => DEFAULT_ERP_PREFS);
});

function Search() {
  return <output data-testid="search">{useLocation().search}</output>;
}

function renderDesk(path = '/erp/support') {
  render(
    <MemoryRouter initialEntries={[path]}>
      <SupportDeskPage />
      <Search />
    </MemoryRouter>,
  );
}

describe('SupportDeskPage', () => {
  it('combines subject, priority and assignment filters without changing the desk totals', () => {
    answers[ACTIVE] = {
      items: [
        { id: 't1', subject: 'Till offline', status: 'open', priority: 'urgent' },
        { id: 't2', subject: 'Till busy', status: 'open', priority: 'high', assigned_to_id: 'u1' },
        { id: 't3', subject: 'Printer', status: 'open', priority: 'normal' },
      ],
      total: 3,
    };
    renderDesk();
    fireEvent.change(screen.getByLabelText('Search this desk'), { target: { value: 'till' } });
    fireEvent.change(screen.getByLabelText('Needs attention'), { target: { value: 'urgent' } });
    fireEvent.change(screen.getByLabelText('Assigned to'), { target: { value: 'unassigned' } });
    expect(screen.getByRole('link', { name: 'Till offline' })).toBeTruthy();
    expect(screen.queryByText('Till busy')).toBeNull();
    expect(screen.queryByText('Printer')).toBeNull();
    expect(screen.getByLabelText('Desk figures').textContent).toContain('Open3');
  });

  it('shows the board with its figures, when they were read, and the n shortcut', () => {
    answers[ACTIVE] = {
      items: [{ id: 't1', subject: 'Till offline', status: 'open', priority: 'urgent' }],
      total: 1,
    };
    answers[DONE] = {
      items: [{ id: 't2', subject: 'Refund sent', status: 'resolved', priority: 'low' }],
      total: 1,
    };
    renderDesk();
    expect(screen.getByRole('link', { name: 'Till offline' })).toBeTruthy();
    expect(screen.getByRole('link', { name: 'Refund sent' })).toBeTruthy();
    expect(screen.getByRole('link', { name: 'New ticket' }).getAttribute('aria-keyshortcuts')).toBe(
      'n',
    );
    expect(screen.getByText(/^Updated/)).toBeTruthy();
  });

  it('keeps the desk picked in the URL', () => {
    renderDesk();
    fireEvent.click(screen.getByRole('button', { name: 'Cases' }));
    expect(screen.getByTestId('search').textContent).toBe('?kind=cases');
  });

  it('shows a failed read as the card with a retry', () => {
    failing.add(ACTIVE);
    renderDesk();
    expect(screen.getByRole('alert').textContent).toContain('Could not load the desk');
    fireEvent.click(screen.getByRole('button', { name: 'Try again' }));
    expect(reloads.get(ACTIVE)).toHaveBeenCalledTimes(1);
    expect(reloads.get(DONE)).toHaveBeenCalledTimes(1);
  });

  it('says there is nothing yet only when the desk is empty', () => {
    renderDesk();
    expect(screen.getByText('Create your first ticket')).toBeTruthy();
  });

  it('says every ticket is archived instead of offering a first one', () => {
    const everOnTheBoard = JSON.stringify({
      status: { $in: ['open', 'pending', 'resolved', 'closed'] },
    });
    answers[`entity:Ticket:desk:ever:${everOnTheBoard}`] = { items: [], total: 4 };
    renderDesk();
    expect(screen.getByRole('heading', { name: 'All tickets are archived' })).toBeTruthy();
    expect(screen.queryByText('Create your first ticket')).toBeNull();
    expect(screen.getByRole('link', { name: 'Show archived' }).getAttribute('href')).toBe(
      '/erp/support/tickets?archived=1',
    );
    expect(screen.getAllByRole('link', { name: 'New ticket' }).length).toBeGreaterThan(0);
  });

  it('offers the queue of cases to someone who may not see tickets', () => {
    denied.add('tickets:view');
    renderDesk();
    expect(screen.getByText('Create your first case')).toBeTruthy();
    expect(screen.getByRole('link', { name: 'Queue by priority' }).getAttribute('href')).toMatch(
      /\/queue\?kind=cases$/,
    );
  });
});
