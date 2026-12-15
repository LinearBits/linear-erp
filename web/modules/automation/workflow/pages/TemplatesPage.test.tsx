// @vitest-environment happy-dom
import type { ReactNode } from 'react';
import { cleanup, fireEvent, render, screen, within } from '@testing-library/react';
import { MemoryRouter, useLocation } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { DEFAULT_ERP_PREFS, updateErpPrefs } from '@erp/hooks/useErpPrefs';
import type { WorkflowTemplate } from '../lib/templates';

const mocks = vi.hoisted(() => ({
  templates: undefined as readonly WorkflowTemplate[] | undefined,
  error: null as string | null,
  reload: vi.fn(),
}));

vi.mock('@erp-platform/api/useErpResource', () => ({
  invalidateErpResources: vi.fn(),
  useErpResource: (key: string | null) => {
    const own = key === 'workflow:templates';
    return {
      data: own ? mocks.templates : undefined,
      error: own ? mocks.error : null,
      errorStatus: null,
      loading: false,
      reload: mocks.reload,
      updatedAt: null,
    };
  },
}));
vi.mock('@erp/hooks/useErpSession', () => ({
  useErpCan: () => () => true,
  useErpRole: () => 'member',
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

import TemplatesPage from './TemplatesPage';

const TEMPLATE: WorkflowTemplate = {
  id: 'builtin:reminders',
  name: 'Invoice reminders',
  description: 'Mails customers before an invoice falls due',
  tags: ['finance'],
  trigger: 'scheduled',
  source: 'builtin',
  steps: [],
};

function Where() {
  const location = useLocation();
  return <output aria-label="Location">{location.search}</output>;
}

function renderPage(at = '/erp/workflow/templates') {
  render(
    <MemoryRouter initialEntries={[at]}>
      <TemplatesPage />
      <Where />
    </MemoryRouter>,
  );
}

afterEach(() => {
  cleanup();
  mocks.templates = undefined;
  mocks.error = null;
  mocks.reload.mockClear();
  updateErpPrefs(() => DEFAULT_ERP_PREFS);
});

describe('TemplatesPage', () => {
  it('shows each template with a way to use it', () => {
    mocks.templates = [TEMPLATE];
    renderPage();
    const list = screen.getByRole('list', { name: 'Workflow templates' });
    expect(list.textContent).toContain('Invoice reminders');
    expect(screen.getByRole('button', { name: 'Use template Invoice reminders' })).toBeTruthy();
  });

  it('reads the search and source from the URL and clears both when nothing matches', () => {
    mocks.templates = [TEMPLATE];
    renderPage('/erp/workflow/templates?q=payroll&source=own');
    expect(screen.getByText('No matches for “payroll”')).toBeTruthy();
    expect(screen.queryByText('No templates yet')).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: 'Clear filters' }));
    expect(screen.getByRole('status', { name: 'Location' }).textContent).toBe('');
    expect(screen.getByRole('list', { name: 'Workflow templates' })).toBeTruthy();
    expect(document.activeElement).toBe(
      screen.getByRole('searchbox', { name: 'Search templates' }),
    );
  });

  it('prints the search and source with the templates', () => {
    mocks.templates = [TEMPLATE];
    renderPage('/erp/workflow/templates?q=invoice&source=builtin');
    expect(screen.getByRole('group', { name: 'Find templates' }).getAttribute('data-print')).toBe(
      'params',
    );
    const search = screen.getByRole('searchbox', { name: 'Search templates' });
    expect(search.closest('[data-print-text]')?.getAttribute('data-print-text')).toBe(
      'Search: “invoice”',
    );
  });

  it('keeps the first-run empty state when there are no templates', () => {
    mocks.templates = [];
    renderPage();
    expect(screen.getByText('No templates yet')).toBeTruthy();
  });

  it('shows a failed read with a retry', () => {
    mocks.error = 'Offline';
    renderPage();
    const alert = screen.getByRole('alert');
    expect(alert.textContent).toContain('Templates could not be loaded');
    fireEvent.click(within(alert).getByRole('button', { name: 'Try again' }));
    expect(mocks.reload).toHaveBeenCalled();
  });
});
