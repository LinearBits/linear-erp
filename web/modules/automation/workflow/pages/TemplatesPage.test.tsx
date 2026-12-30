// @vitest-environment happy-dom
import type { ReactNode } from 'react';
import { act, cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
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
  updateTemplate: vi.fn(),
  deleteTemplate: vi.fn(),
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
  updateTemplate: mocks.updateTemplate,
  deleteTemplate: mocks.deleteTemplate,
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
import { templateLibrary } from '@/lib/templates';
import { INSTALLED_KEY } from '../lib/marketplace';
import { parseTemplate } from '../lib/templates';
import TemplatesPage from './TemplatesPage';

const TEMPLATES = 'workflow:templates';
const APPS = 'workflow:automation-catalog';

const EMPTY_SETTING_TEXTS = { description: '', steps: {}, roles: {} };
const EMPTY_STORED = { icon: '', tags: [], nodes: [], edges: [] };

const PLAIN: WorkflowTemplate = {
  id: 'builtin:hello',
  name: 'Say hello',
  description: 'Writes to a new colleague',
  tags: [],
  trigger: 'manual',
  source: 'builtin',
  steps: [],
  settings: [],
  settingTexts: EMPTY_SETTING_TEXTS,
  stored: EMPTY_STORED,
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
  mocks.updateTemplate.mockReset();
  mocks.deleteTemplate.mockReset();
  updateErpPrefs(() => DEFAULT_ERP_PREFS);
});

describe('TemplatesPage', () => {
  it('finds recently used templates and narrows them by setup', () => {
    show([PLAIN, INVOICES, OWN]);
    templateLibrary('erp', 'workflow-templates').markUsed(INVOICES.id);
    renderPage('/erp/workflow/templates?source=recent');
    expect(screen.getByText('Invoice reminders')).toBeTruthy();
    expect(screen.queryByText('Our own check')).toBeNull();
    fireEvent.change(screen.getByLabelText('Template setup'), { target: { value: 'simple' } });
    expect(screen.queryByText('Invoice reminders')).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: 'Clear filters' }));
    expect(where()).toBe('/erp/workflow/templates');
    expect(screen.getByText('Our own check')).toBeTruthy();
  });

  it('compares two templates and opens one without creating a workflow', () => {
    show([PLAIN, INVOICES, OWN]);
    renderPage();
    fireEvent.click(screen.getByRole('button', { name: 'Compare Say hello' }));
    fireEvent.click(screen.getByRole('button', { name: 'Compare Invoice reminders' }));
    expect(
      screen.getByRole<HTMLButtonElement>('button', { name: 'Compare Our own check' }).disabled,
    ).toBe(true);
    fireEvent.click(screen.getByRole('button', { name: 'Compare templates' }));
    const sheet = within(screen.getByRole('dialog', { name: 'Compare templates' }));
    expect(sheet.getByText('Ask for a decision')).toBeTruthy();
    expect(sheet.getByText('Say hello')).toBeTruthy();
    fireEvent.click(sheet.getByRole('button', { name: 'Use Invoice reminders' }));
    expect(screen.getByRole('dialog', { name: 'Invoice reminders' })).toBeTruthy();
    expect(mocks.instantiateTemplate).not.toHaveBeenCalled();
  });

  it('blocks a direct link to a disabled app and skips installation without edit rights', () => {
    mocks.role = 'tenant_admin';
    mocks.denied.add('workflows:edit');
    show([TILL, LIBRARY], { [INSTALLED_KEY]: { data: new Set() } });
    renderPage('/erp/workflow/templates?use=builtin%3Atill');
    expect(screen.queryByRole('dialog')).toBeNull();
    expect(screen.getByText('This template is unavailable')).toBeTruthy();
    expect(screen.queryByRole('button', { name: /^Install/ })).toBeNull();
  });

  it('refreshes installation data for admins and withholds installs if a refresh failed', () => {
    mocks.role = 'tenant_admin';
    show([LIBRARY], { [INSTALLED_KEY]: { data: new Set(), error: 'Offline' } });
    renderPage();
    expect(screen.queryByRole('button', { name: /^Install/ })).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: 'Refresh' }));
    expect(mocks.reload).toHaveBeenCalledWith(INSTALLED_KEY);
  });
  it('groups the templates by app, those for any app last, with what starts them', () => {
    show([PLAIN, INVOICES]);
    renderPage();
    expect(lists().map((list) => list.getAttribute('aria-label'))).toEqual([
      'Templates for Accounting',
      'Templates for any app',
    ]);
    const accounting = screen.getByRole('list', { name: 'Templates for Accounting' });
    expect(accounting.textContent).toContain('Invoice overdue (every day until paid)');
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
    const sheet = within(screen.getByRole('dialog', { name: 'Invoice reminders' }));
    expect(sheet.getByText('Ask for a decision')).toBeTruthy();
    expect(mocks.instantiateTemplate).not.toHaveBeenCalled();
    const name = sheet.getByRole('textbox', { name: /Workflow name/ });
    expect(name).toHaveProperty('value', 'Invoice reminders');
    fireEvent.change(name, { target: { value: 'Chase late invoices' } });
    await act(async () => {
      fireEvent.click(sheet.getByRole('button', { name: 'Create workflow' }));
    });
    expect(mocks.instantiateTemplate).toHaveBeenCalledWith(
      'builtin:reminders',
      'Chase late invoices',
      {},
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
    expect(screen.getByRole('dialog', { name: 'Invoice reminders' })).toBeTruthy();
    expect(where()).toBe('/erp/workflow/templates?use=builtin%3Areminders');
  });

  it('is only to look at for somebody who may not create workflows', () => {
    mocks.denied.add('workflows:create');
    show([INVOICES]);
    renderPage();
    expect(screen.getByText('Invoice reminders')).toBeTruthy();
    expect(screen.queryByRole('button', { name: /Use template/ })).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: 'See the steps of Invoice reminders' }));
    const sheet = screen.getByRole('dialog', { name: 'Invoice reminders' });
    expect(within(sheet).queryByRole('button', { name: 'Create workflow' })).toBeNull();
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

  it('shows the steps and values first, and creates the workflow with what was filled in', async () => {
    show([TEMPLATE]);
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

  it('renames and deletes only the company’s own templates, and asks before deleting', async () => {
    show([OWN, TEMPLATE]);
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
    show([OWN]);
    renderPage();
    expect(screen.queryByRole('button', { name: 'Edit Our own check' })).toBeNull();
    expect(screen.queryByRole('button', { name: 'Delete Our own check' })).toBeNull();
  });

  it('stars a template and keeps the area in the URL', () => {
    show([TEMPLATE, OWN]);
    renderPage();
    const star = screen.getByRole('button', { name: 'Star Our own check' });
    fireEvent.click(star);
    expect(
      screen.getByRole('button', { name: 'Star Our own check' }).getAttribute('aria-pressed'),
    ).toBe('true');
    fireEvent.change(screen.getByRole('combobox', { name: 'Area' }), {
      target: { value: 'finance' },
    });
    expect(where()).toBe('/erp/workflow/templates?area=finance');
    expect(screen.queryByText('Our own check')).toBeNull();
  });
});
