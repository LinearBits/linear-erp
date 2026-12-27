// @vitest-environment happy-dom
import type { ReactNode } from 'react';
import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { MemoryRouter, useLocation } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { DEFAULT_ERP_PREFS, updateErpPrefs } from '@erp/hooks/useErpPrefs';
import type { WorkflowTemplate } from '../lib/templates';

const mocks = vi.hoisted(() => ({
  templates: undefined as readonly WorkflowTemplate[] | undefined,
  error: null as string | null,
  reload: vi.fn(),
  denied: new Set<string>(),
  instantiateTemplate: vi.fn(),
  updateTemplate: vi.fn(),
  deleteTemplate: vi.fn(),
}));

vi.mock('../lib/templates', async (original) => ({
  ...(await original<object>()),
  instantiateTemplate: mocks.instantiateTemplate,
  updateTemplate: mocks.updateTemplate,
  deleteTemplate: mocks.deleteTemplate,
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
  useErpCan: () => (permission: string) => !mocks.denied.has(permission),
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

import { parseTemplate } from '../lib/templates';
import TemplatesPage from './TemplatesPage';

function read(row: Record<string, unknown>): WorkflowTemplate {
  const template = parseTemplate(row);
  if (!template) throw new Error('no template');
  return template;
}

const TEMPLATE = read({
  id: 'builtin:reminders',
  name: 'Invoice reminders',
  description: 'Mails customers before an invoice falls due',
  tags: ['finance'],
  trigger: 'scheduled',
  builtin: true,
  settings: [
    { key: 'wait', label: 'Days before', kind: 'days', default: '3', min: 1, max: 365 },
    { key: 'approver', label: 'Who decides', kind: 'role', default: 'supervisor' },
  ],
  settingTexts: { description: 'Mails customers [[wait]] before an invoice falls due' },
});

const OWN = read({ id: 'mine', name: 'Our own check', description: 'Ours', tags: ['sales'] });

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
  mocks.denied.clear();
  vi.clearAllMocks();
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

  it('shows the steps and values first, and creates the workflow with what was filled in', async () => {
    mocks.templates = [TEMPLATE];
    mocks.instantiateTemplate.mockResolvedValue({ id: 'wf-1', name: 'Late invoices' });
    renderPage();
    fireEvent.click(screen.getByRole('button', { name: 'Use template Invoice reminders' }));
    const sheet = screen.getByRole('dialog', { name: 'Invoice reminders' });
    expect(
      within(sheet).getByText('Mails customers 3 days before an invoice falls due'),
    ).toBeTruthy();

    const days = within(sheet).getByRole('textbox', { name: 'Days before' });
    fireEvent.change(days, { target: { value: '900' } });
    fireEvent.click(within(sheet).getByRole('button', { name: 'Create workflow' }));
    expect(mocks.instantiateTemplate).not.toHaveBeenCalled();
    expect(within(sheet).getByText('Enter a number from 1 to 365')).toBeTruthy();

    fireEvent.change(days, { target: { value: '10' } });
    expect(
      within(sheet).getByText('Mails customers 10 days before an invoice falls due'),
    ).toBeTruthy();
    fireEvent.click(within(sheet).getByRole('button', { name: 'Company admin' }));
    fireEvent.change(within(sheet).getByLabelText(/Workflow name/), {
      target: { value: 'Late invoices' },
    });
    fireEvent.click(within(sheet).getByRole('button', { name: 'Create workflow' }));
    expect(mocks.instantiateTemplate).toHaveBeenCalledWith('builtin:reminders', 'Late invoices', {
      wait: '10',
      approver: 'company_admin',
    });
  });

  it('lets people who may not create workflows read the steps only', () => {
    mocks.denied.add('workflows:create');
    mocks.templates = [TEMPLATE];
    renderPage();
    expect(screen.queryByRole('button', { name: /^Use template/ })).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: 'See the steps of Invoice reminders' }));
    const sheet = screen.getByRole('dialog', { name: 'Invoice reminders' });
    expect(within(sheet).queryByRole('button', { name: 'Create workflow' })).toBeNull();
  });

  it('renames and deletes only the company’s own templates, and asks before deleting', async () => {
    mocks.templates = [OWN, TEMPLATE];
    mocks.updateTemplate.mockResolvedValue(undefined);
    mocks.deleteTemplate.mockResolvedValue(undefined);
    renderPage();
    expect(screen.queryByRole('button', { name: 'Edit Invoice reminders' })).toBeNull();
    expect(screen.queryByRole('button', { name: 'Delete Invoice reminders' })).toBeNull();

    fireEvent.click(screen.getByRole('button', { name: 'Edit Our own check' }));
    const sheet = screen.getByRole('dialog', { name: 'Edit template' });
    fireEvent.change(within(sheet).getByRole('textbox', { name: /Name/ }), {
      target: { value: 'Order check' },
    });
    fireEvent.click(within(sheet).getByRole('button', { name: 'Save changes' }));
    expect(mocks.updateTemplate).toHaveBeenCalledWith(OWN, {
      name: 'Order check',
      description: 'Ours',
      area: 'sales',
    });
    await waitFor(() => expect(screen.queryByRole('dialog', { name: 'Edit template' })).toBeNull());

    fireEvent.click(screen.getByRole('button', { name: 'Delete Our own check' }));
    expect(mocks.deleteTemplate).not.toHaveBeenCalled();
    fireEvent.click(screen.getByRole('button', { name: 'Delete template' }));
    expect(mocks.deleteTemplate).toHaveBeenCalledWith('mine');
  });

  it('hides edit and delete from people without the permission', () => {
    mocks.denied.add('workflows:edit').add('workflows:delete');
    mocks.templates = [OWN];
    renderPage();
    expect(screen.queryByRole('button', { name: 'Edit Our own check' })).toBeNull();
    expect(screen.queryByRole('button', { name: 'Delete Our own check' })).toBeNull();
  });

  it('stars a template and keeps the area in the URL', () => {
    mocks.templates = [TEMPLATE, OWN];
    renderPage();
    const star = screen.getByRole('button', { name: 'Star Our own check' });
    fireEvent.click(star);
    expect(
      screen.getByRole('button', { name: 'Star Our own check' }).getAttribute('aria-pressed'),
    ).toBe('true');
    fireEvent.change(screen.getByRole('combobox', { name: 'Area' }), {
      target: { value: 'finance' },
    });
    expect(screen.getByRole('status', { name: 'Location' }).textContent).toBe('?area=finance');
    expect(screen.queryByText('Our own check')).toBeNull();
  });
});
