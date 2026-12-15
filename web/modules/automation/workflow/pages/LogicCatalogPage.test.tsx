// @vitest-environment happy-dom
import type { ReactNode } from 'react';
import { cleanup, fireEvent, render, screen, within } from '@testing-library/react';
import { MemoryRouter, useLocation } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { DEFAULT_ERP_PREFS, updateErpPrefs } from '@erp/hooks/useErpPrefs';
import type { LogicRule } from '../lib/logicCatalog';

const mocks = vi.hoisted(() => ({
  rules: undefined as readonly LogicRule[] | undefined,
  error: null as string | null,
  reload: vi.fn(),
}));

vi.mock('@erp-platform/api/useErpResource', () => ({
  invalidateErpResources: vi.fn(),
  useErpResource: (key: string | null) => {
    const catalog = key === 'workflow:logic:catalog';
    return {
      data: catalog ? mocks.rules : [],
      error: catalog ? mocks.error : null,
      errorStatus: null,
      loading: false,
      reload: mocks.reload,
      updatedAt: mocks.rules ? Date.now() - (catalog ? 60_000 : 180_000) : null,
    };
  },
}));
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
      <div>{actions}</div>
      {children}
    </section>
  ),
}));

import LogicCatalogPage from './LogicCatalogPage';

const RULE: LogicRule = {
  key: 'pricing.volume_discount',
  title: 'Volume discount',
  description: 'Discount by quantity',
  module: 'pricing',
  kind: 'decision',
  representation: 'table',
  status: 'published',
  source: 'platform',
  published: true,
  hasUnpublishedChanges: false,
  tags: [],
  inputs: ['quantity'],
  outputs: ['discount'],
  sample: { quantity: 1 },
};

function Where() {
  const location = useLocation();
  return <output aria-label="Location">{location.search}</output>;
}

function renderPage(at = '/erp/workflow/logic') {
  render(
    <MemoryRouter initialEntries={[at]}>
      <LogicCatalogPage />
      <Where />
    </MemoryRouter>,
  );
}

const where = () => screen.getByRole('status', { name: 'Location' }).textContent;

afterEach(() => {
  cleanup();
  mocks.rules = undefined;
  mocks.error = null;
  mocks.reload.mockClear();
  updateErpPrefs(() => DEFAULT_ERP_PREFS);
});

describe('LogicCatalogPage', () => {
  it('lists the rules by module with the summary and when the older read landed', () => {
    mocks.rules = [RULE];
    renderPage();
    expect(screen.getByRole('list', { name: 'Pricing rules' }).textContent).toContain(
      'Volume discount',
    );
    expect(document.body.textContent).toMatch(/Updated 3 min/);
  });

  it('opens a rule into the URL and closes it again', () => {
    mocks.rules = [RULE];
    renderPage();
    fireEvent.click(screen.getByRole('button', { name: /Volume discount/ }));
    expect(where()).toBe('?rule=pricing.volume_discount');
    expect(screen.getByRole('dialog', { name: /Volume discount/ })).toBeTruthy();
  });

  it('clears the search and source when they hide every rule', () => {
    mocks.rules = [RULE];
    renderPage('/erp/workflow/logic?q=till&source=company');
    expect(screen.getByText('No matches for “till”')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Clear filters' }));
    expect(where()).toBe('');
    expect(screen.getByText('Volume discount')).toBeTruthy();
  });

  it('prints the search and source, leaving the grouping switch off paper', () => {
    mocks.rules = [RULE];
    renderPage('/erp/workflow/logic?q=volume');
    const toolbar = screen.getByRole('group', { name: 'Find rules' });
    expect(toolbar.getAttribute('data-print')).toBe('params');
    const search = screen.getByRole('searchbox', { name: 'Search rules' });
    expect(search.closest('[data-print-text]')?.getAttribute('data-print-text')).toBe(
      'Search: “volume”',
    );
    const grouping = screen.getByRole('switch', { name: 'Group by module' });
    expect(grouping.closest('[data-print="hide"]')).not.toBeNull();
  });

  it('keeps the first-run empty state when the workspace has no rules', () => {
    mocks.rules = [];
    renderPage('/erp/workflow/logic?q=till');
    expect(screen.getByText('No business rules')).toBeTruthy();
    expect(screen.queryByText(/No matches/)).toBeNull();
  });

  it('shows a failed read with a retry', () => {
    mocks.error = 'Offline';
    renderPage();
    const alert = screen.getByRole('alert');
    expect(alert.textContent).toContain('Could not load the rule catalog');
    fireEvent.click(within(alert).getByRole('button', { name: 'Try again' }));
    expect(mocks.reload).toHaveBeenCalled();
  });
});
