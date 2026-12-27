// @vitest-environment happy-dom
import type { ReactNode } from 'react';
import { act, cleanup, fireEvent, render, screen, within } from '@testing-library/react';
import { MemoryRouter, Route, Routes, useLocation } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';
import type { PlatformModule } from '@linearbits/sdk';
import { DEFAULT_ERP_PREFS, updateErpPrefs } from '@erp/hooks/useErpPrefs';
import type { AutomationCatalog } from '../lib/automationCatalog';
import type { WorkflowTemplate } from '../lib/templates';

interface Read {
  readonly data?: unknown;
  readonly error?: string;
}

const mocks = vi.hoisted(() => ({
  reads: {} as Record<string, Read>,
  role: 'member',
  denied: new Set<string>(),
  reload: vi.fn(),
  instantiateTemplate: vi.fn(),
}));

vi.mock('@erp-platform/api/useErpResource', () => ({
  invalidateErpResources: vi.fn(),
  useErpResource: (key: string | null) => {
    const read = key ? mocks.reads[key] : undefined;
    return {
      data: read?.data,
      error: read?.error ?? null,
      errorStatus: null,
      loading: false,
      reload: () => mocks.reload(key),
      updatedAt: null,
    };
  },
}));
vi.mock('../lib/templates', async (importOriginal) => ({
  ...(await importOriginal<typeof import('../lib/templates')>()),
  instantiateTemplate: mocks.instantiateTemplate,
}));
vi.mock('@erp/hooks/useErpSession', () => ({
  useErpCan: () => (permission: string) => !mocks.denied.has(permission),
  useErpRole: () => mocks.role,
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

import { ErpRegistryContext } from '@erp/components/registryContext';
import { INSTALLED_KEY } from '../lib/marketplace';
import TemplatesPage from './TemplatesPage';

const TEMPLATES = 'workflow:templates';
const APPS = 'workflow:automation-catalog';

const PLAIN: WorkflowTemplate = {
  id: 'builtin:hello',
  name: 'Say hello',
  description: 'Writes to a new colleague',
  tags: [],
  trigger: 'manual',
  source: 'builtin',
  steps: [],
};
const INVOICES: WorkflowTemplate = {
  ...PLAIN,
  id: 'builtin:reminders',
  name: 'Invoice reminders',
  description: 'Mails customers when an invoice is overdue',
  tags: ['finance'],
  trigger: 'invoice.overdue',
  steps: [
    {
      id: 'start',
      title: 'Start',
      kind: 'trigger',
      data: { title: 'Start', event: 'invoice.overdue' },
    },
    {
      id: 'ask',
      title: 'Ask for a decision',
      kind: 'action',
      data: {
        title: 'Ask for a decision',
        actionType: 'request_approval',
        params: { title: 'Write it off?', approverType: 'role', approverRole: '' },
      },
    },
  ],
};
const TILL: WorkflowTemplate = {
  ...PLAIN,
  id: 'builtin:till',
  name: 'Till differences',
  tags: ['pos'],
  trigger: 'pos.session.closed',
};
const LIBRARY: WorkflowTemplate = {
  ...PLAIN,
  id: 'platform-wf:restock',
  name: 'Restock',
  source: 'platform',
};

const CATALOG: AutomationCatalog = {
  stepTypes: {},
  entities: [
    {
      type: 'Invoice',
      module: 'finance',
      moduleEnabled: true,
      readable: true,
      creatable: true,
      updatable: true,
      deletable: false,
    },
  ],
  actions: [],
  triggers: [],
  rules: [],
  decisionTables: [],
  edgeFunctions: [],
  modules: { finance: true, pos: false },
  generatedAt: '',
};
const MODULES = [
  { id: 'finance', title: 'Accounting', backendModules: ['finance'] },
  { id: 'pos', title: 'Point of sale', backendModules: ['pos'] },
] as unknown as readonly PlatformModule[];

function Where() {
  const location = useLocation();
  return <output aria-label="Location">{`${location.pathname}${location.search}`}</output>;
}

function renderPage(at = '/erp/workflow/templates') {
  render(
    <ErpRegistryContext.Provider
      value={{ modules: MODULES, enabledModules: undefined, can: () => true }}
    >
      <MemoryRouter initialEntries={[at]}>
        <Routes>
          <Route path="/erp/workflow/templates" element={<TemplatesPage />} />
          <Route path="*" element={null} />
        </Routes>
        <Where />
      </MemoryRouter>
    </ErpRegistryContext.Provider>,
  );
}

const show = (templates: readonly WorkflowTemplate[], reads: Record<string, Read> = {}) => {
  mocks.reads = { [TEMPLATES]: { data: templates }, [APPS]: { data: CATALOG }, ...reads };
};
const where = () => screen.getByRole('status', { name: 'Location' }).textContent;
const lists = () => screen.getAllByRole('list', { name: /^Templates for/ });

afterEach(() => {
  cleanup();
  mocks.reads = {};
  mocks.role = 'member';
  mocks.denied.clear();
  mocks.reload.mockClear();
  mocks.instantiateTemplate.mockReset();
  updateErpPrefs(() => DEFAULT_ERP_PREFS);
});

describe('TemplatesPage', () => {
  it('groups the templates by app, those for any app last, with what starts them', () => {
    show([PLAIN, INVOICES]);
    renderPage();
    expect(lists().map((list) => list.getAttribute('aria-label'))).toEqual([
      'Templates for Accounting',
      'Templates for any app',
    ]);
    const accounting = screen.getByRole('list', { name: 'Templates for Accounting' });
    expect(accounting.textContent).toContain('Every day while an invoice is overdue');
    expect(accounting.textContent).toContain('Works with Accounting. You fill in: role.');
    expect(screen.getByRole('button', { name: 'Use template Invoice reminders' })).toBeTruthy();
  });

  it('leaves out templates for apps that are off, and says which', () => {
    show([INVOICES, TILL]);
    renderPage();
    expect(screen.queryByText('Till differences')).toBeNull();
    expect(
      screen.getByText('1 template for Point of sale is not shown, because the app is turned off.'),
    ).toBeTruthy();
  });

  it('says so when every template is for an app that is off', () => {
    show([TILL]);
    renderPage();
    expect(screen.getByText('No templates for the apps that are on')).toBeTruthy();
    expect(document.body.textContent).toContain('There are templates for Point of sale.');
  });

  it('lists every template, and says why, while the apps cannot be read', () => {
    show([INVOICES, TILL], { [APPS]: { error: 'Offline' } });
    renderPage();
    expect(screen.getByText('Till differences')).toBeTruthy();
    expect(document.body.textContent).toContain(
      'Could not load which apps are on, so every template is listed',
    );
  });

  it('shows the steps and asks for a name before it makes a workflow', async () => {
    show([INVOICES]);
    mocks.instantiateTemplate.mockResolvedValue({ id: 'w9' });
    renderPage();
    fireEvent.click(screen.getByRole('button', { name: 'Use template Invoice reminders' }));
    const sheet = within(screen.getByRole('dialog', { name: 'Use “Invoice reminders”' }));
    expect(sheet.getByText('Ask for a decision')).toBeTruthy();
    expect(mocks.instantiateTemplate).not.toHaveBeenCalled();
    const name = sheet.getByRole('textbox', { name: /^Name/ });
    expect(name).toHaveProperty('value', 'Invoice reminders');
    fireEvent.change(name, { target: { value: ' ' } });
    expect(sheet.getByText('Enter a name for the workflow')).toBeTruthy();
    expect(sheet.getByRole('button', { name: 'Create workflow' })).toHaveProperty('disabled', true);
    fireEvent.change(name, { target: { value: 'Chase late invoices' } });
    await act(async () => {
      fireEvent.click(sheet.getByRole('button', { name: 'Create workflow' }));
    });
    expect(mocks.instantiateTemplate).toHaveBeenCalledWith(
      'builtin:reminders',
      'Chase late invoices',
    );
    expect(where()).toBe('/erp/workflow/canvas/w9');
  });

  it('keeps the sheet open when the workflow could not be made', async () => {
    show([INVOICES]);
    mocks.instantiateTemplate.mockRejectedValue(new Error('Offline'));
    renderPage();
    fireEvent.click(screen.getByRole('button', { name: 'Use template Invoice reminders' }));
    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: 'Create workflow' }));
    });
    expect(screen.getByRole('dialog', { name: 'Use “Invoice reminders”' })).toBeTruthy();
    expect(where()).toBe('/erp/workflow/templates');
  });

  it('is only to look at for somebody who may not create workflows', () => {
    mocks.denied.add('workflows:create');
    show([INVOICES]);
    renderPage();
    expect(screen.getByText('Invoice reminders')).toBeTruthy();
    expect(screen.queryByRole('button', { name: /Use template/ })).toBeNull();
  });

  it('offers to install a library template only once it knows what is installed', () => {
    mocks.role = 'tenant_admin';
    show([LIBRARY], { [INSTALLED_KEY]: { data: new Set() } });
    renderPage();
    expect(screen.getByRole('button', { name: 'Install Restock into the workspace' })).toBeTruthy();
    cleanup();
    show([LIBRARY], { [INSTALLED_KEY]: { error: 'Offline' } });
    renderPage();
    expect(screen.queryByRole('button', { name: /^Install/ })).toBeNull();
    expect(document.body.textContent).toContain('which templates are already in your workspace');
  });

  it('reads the search and source from the URL and clears both when nothing matches', () => {
    show([INVOICES]);
    renderPage('/erp/workflow/templates?q=payroll&source=own');
    expect(screen.getByText('No matches for “payroll”')).toBeTruthy();
    expect(screen.queryByText('No templates yet')).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: 'Clear filters' }));
    expect(where()).toBe('/erp/workflow/templates');
    expect(lists()).toHaveLength(1);
    expect(document.activeElement).toBe(
      screen.getByRole('searchbox', { name: 'Search templates' }),
    );
  });

  it('prints the search and source with the templates', () => {
    show([INVOICES]);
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
    show([]);
    renderPage();
    expect(screen.getByText('No templates yet')).toBeTruthy();
  });

  it('shows a failed read with a retry', () => {
    mocks.reads = { [TEMPLATES]: { error: 'Offline' }, [APPS]: { data: CATALOG } };
    renderPage();
    const alert = screen.getByRole('alert');
    expect(alert.textContent).toContain('Templates could not be loaded');
    fireEvent.click(within(alert).getByRole('button', { name: 'Try again' }));
    expect(mocks.reload).toHaveBeenCalledWith(TEMPLATES);
  });
});
