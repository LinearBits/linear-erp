// @vitest-environment happy-dom
import type { ReactNode, Ref } from 'react';
import { act, cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { MemoryRouter, Route, Routes, useLocation } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';
import type { AutomationCatalog } from '../lib/automationCatalog';
import type { WorkflowSummary } from '../lib/workflowApi';

const mocks = vi.hoisted(() => ({
  rows: undefined as readonly WorkflowSummary[] | undefined,
  error: null as string | null,
  reload: vi.fn(),
  catalog: undefined as AutomationCatalog | undefined,
  catalogError: null as string | null,
  /** The workflows with a version that waits for approval. */
  waiting: [] as readonly { readonly workflowId: string }[],
  waitingError: null as string | null,
  denied: new Set<string>(),
  deleteWorkflow: vi.fn(),
  createWorkflow: vi.fn(),
  startRun: vi.fn(),
  setWorkflowEnabled: vi.fn(),
  toast:
    vi.fn<
      (message: string, tone: string, action?: { label: string; onClick: () => void }) => void
    >(),
}));

vi.mock('@erp-platform/api/useErpResource', () => ({
  invalidateErpResources: vi.fn(),
  useErpResource: (key: string | null) => {
    const own = key === 'workflow:documents';
    const catalog = key === 'workflow:automation-catalog';
    const waiting = key === 'workflow:documents:waiting';
    return {
      data: own ? mocks.rows : catalog ? mocks.catalog : waiting ? mocks.waiting : undefined,
      error: own ? mocks.error : catalog ? mocks.catalogError : waiting ? mocks.waitingError : null,
      errorStatus: null,
      loading: false,
      reload: own ? mocks.reload : vi.fn(),
      updatedAt: own && mocks.rows ? Date.now() - 120_000 : null,
    };
  },
}));
vi.mock('../lib/workflowApi', async (importOriginal) => ({
  ...(await importOriginal<typeof import('../lib/workflowApi')>()),
  deleteWorkflow: mocks.deleteWorkflow,
  createWorkflow: mocks.createWorkflow,
  setWorkflowEnabled: mocks.setWorkflowEnabled,
}));
vi.mock('@linearbits/sdk/ui', async (importOriginal) => {
  const toaster = { push: mocks.toast };
  return {
    ...(await importOriginal<typeof import('@linearbits/sdk/ui')>()),
    useToast: () => toaster,
  };
});
vi.mock('../lib/runs', async (importOriginal) => ({
  ...(await importOriginal<typeof import('../lib/runs')>()),
  startRun: mocks.startRun,
}));
vi.mock('@erp/hooks/useErpSession', () => ({
  useErpCan: () => (permission: string) => !mocks.denied.has(permission),
  useErpSession: () => ({ status: 'idle', epoch: 0 }),
}));
vi.mock('@erp/components/RefPicker', () => ({
  RefPicker: ({
    label,
    value,
    onChange,
    inputRef,
  }: {
    readonly label: string;
    readonly value: string;
    readonly onChange: (id: string) => void;
    readonly inputRef?: Ref<HTMLInputElement>;
  }) => (
    <input
      ref={inputRef}
      aria-label={label}
      value={value}
      onChange={(event) => onChange(event.target.value)}
    />
  ),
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

import WorkflowListPage from './WorkflowListPage';

const ROW: WorkflowSummary = {
  id: 'w1',
  name: 'Invoice reminders',
  description: 'Mails customers before an invoice falls due',
  enabled: true,
  trigger: 'schedule',
  triggerEntityType: '',
  tags: [],
  updatedAt: '2026-11-30T09:00:00Z',
  canChange: true,
  canShare: true,
  ownerName: 'Sara',
  recent: { runs: 0, failed: 0 },
};
const OTHER: WorkflowSummary = { ...ROW, id: 'w2', name: 'Low stock alert', enabled: false };
const ORDERS: WorkflowSummary = {
  ...ROW,
  id: 'w3',
  name: 'Large orders',
  description: '',
  trigger: 'entity.created',
  triggerEntityType: 'SalesOrder',
  publishedRevisionId: 'r1',
  lastRun: { id: 'run-7', status: 'error', at: '2026-11-30T09:00:00Z', test: false },
  recent: { runs: 9, failed: 2 },
};
const INVOICES: WorkflowSummary = {
  ...ROW,
  id: 'w4',
  name: 'Thank for payment',
  description: '',
  trigger: 'invoice.paid',
  lastRun: { id: 'run-8', status: 'completed', at: '2026-11-30T09:00:00Z', test: true },
};
const BY_HAND: WorkflowSummary = {
  ...ROW,
  id: 'w5',
  name: 'Chase an invoice',
  trigger: 'manual',
  tags: ['entity:Invoice'],
};

const entity = (type: string, module: string) => ({
  type,
  module,
  moduleEnabled: true,
  readable: true,
  creatable: true,
  updatable: true,
  deletable: true,
});
const CATALOG: AutomationCatalog = {
  stepTypes: {},
  entities: [entity('SalesOrder', 'sales'), entity('Invoice', 'finance')],
  actions: [],
  triggers: [],
  rules: [],
  decisionTables: [],
  edgeFunctions: [],
  modules: { sales: true, finance: true },
  generatedAt: '',
};

function Where() {
  const location = useLocation();
  return <output aria-label="Location">{`${location.pathname}${location.search}`}</output>;
}

function page(at: string) {
  return (
    <MemoryRouter initialEntries={[at]}>
      <Routes>
        <Route path="/erp/workflow" element={<WorkflowListPage />} />
        <Route path="*" element={null} />
      </Routes>
      <Where />
    </MemoryRouter>
  );
}

function renderPage(at = '/erp/workflow') {
  const view = render(page(at));
  return () => view.rerender(page(at));
}

const where = () => screen.getByRole('status', { name: 'Location' }).textContent;
const row = (id: string) => {
  const found = screen.getByRole('table').querySelector<HTMLElement>(`tr[data-row-key="${id}"]`);
  if (!found) throw new Error(`no row ${id}`);
  return found;
};
const shownIds = () =>
  [...screen.getByRole('table').querySelectorAll('tbody tr')].map((tr) =>
    tr.getAttribute('data-row-key'),
  );

afterEach(() => {
  cleanup();
  mocks.rows = undefined;
  mocks.error = null;
  mocks.catalog = undefined;
  mocks.catalogError = null;
  mocks.waiting = [];
  mocks.waitingError = null;
  mocks.denied.clear();
  mocks.reload.mockClear();
  mocks.deleteWorkflow.mockReset();
  mocks.createWorkflow.mockReset();
  mocks.startRun.mockReset();
  mocks.setWorkflowEnabled.mockReset();
  mocks.toast.mockReset();
});

describe('WorkflowListPage', () => {
  it('lists the workflows with how many are shown and when they were read', () => {
    mocks.rows = [ROW, OTHER];
    renderPage();
    const table = screen.getByRole('table', { name: 'Workflows' });
    expect(table.textContent).toContain('Invoice reminders');
    expect(table.querySelector('time')?.getAttribute('dateTime')).toBe('2026-11-30T09:00:00.000Z');
    expect(screen.getByText('2 workflows')).toBeTruthy();
    expect(document.body.textContent).toMatch(/Updated 2 min/);
  });

  it('says what starts each workflow and which record and app it is about', () => {
    mocks.catalog = CATALOG;
    mocks.rows = [ORDERS, INVOICES, ROW];
    renderPage();
    expect(row('w3').textContent).toContain('When a sales order is created');
    expect(row('w3').textContent).toContain('Sales order');
    expect(row('w4').textContent).toContain('When an invoice is paid');
    expect(row('w4').textContent).toContain('Finance');
    expect(document.body.textContent).not.toMatch(/entity\.created|invoice\.paid|SalesOrder/);
  });

  it('shows how the last run went, links to it, and counts the failed ones of the week', () => {
    mocks.rows = [ORDERS, INVOICES, ROW];
    renderPage();
    const failed = within(row('w3'));
    expect(failed.getByText('2 of 9 runs failed this week')).toBeTruthy();
    expect(row('w4').textContent).toContain('a test');
    expect(row('w1').textContent).toContain('Never');
    fireEvent.click(failed.getByRole('link', { name: /Failed .* See the run/ }));
    expect(where()).toBe('/erp/workflow/executions/run-7');
  });

  it('narrows to one app and one kind of record, and keeps both in the URL', () => {
    mocks.catalog = CATALOG;
    mocks.rows = [ORDERS, INVOICES, BY_HAND, ROW];
    renderPage();
    fireEvent.click(screen.getByRole('button', { name: 'Filters' }));
    fireEvent.change(screen.getByRole('combobox', { name: 'App' }), {
      target: { value: 'finance' },
    });
    expect(where()).toBe('/erp/workflow?app=finance');
    expect(shownIds()).toEqual(['w4', 'w5']);
    fireEvent.change(screen.getByRole('combobox', { name: 'Record' }), {
      target: { value: 'Invoice' },
    });
    expect(where()).toBe('/erp/workflow?app=finance&record=Invoice');
    expect(screen.getByRole('link', { name: 'Connections' }).getAttribute('href')).toBe(
      '/erp/workflow/connections?record=Invoice',
    );
  });

  it('opens on the kind of record in the link, also when no workflow is about it', () => {
    mocks.catalog = CATALOG;
    mocks.rows = [ORDERS, INVOICES];
    renderPage('/erp/workflow?record=SalesOrder');
    expect(shownIds()).toEqual(['w3']);
    cleanup();
    renderPage('/erp/workflow?record=PurchaseOrder');
    expect(screen.getByText('No workflow matches this filter')).toBeTruthy();
    expect(
      screen.getByRole<HTMLSelectElement>('combobox', { name: 'Record' }).selectedOptions[0]
        ?.textContent,
    ).toBe('Purchase order');
  });

  it('says that the apps are missing when they could not be read, and keeps the list', () => {
    mocks.rows = [ORDERS];
    mocks.catalogError = 'Offline';
    renderPage();
    expect(document.body.textContent).toContain('which app each workflow belongs to');
    expect(shownIds()).toEqual(['w3']);
  });

  it('keeps the search in the URL and offers a way out when it hides every workflow', () => {
    mocks.rows = [ROW];
    renderPage('/erp/workflow?q=zzz&state=off&app=finance&record=Invoice');
    expect(screen.getByText('No matches for “zzz”')).toBeTruthy();
    expect(screen.queryByText('Create your first workflow')).toBeNull();
    expect(screen.getByText('Showing 0 of 1 workflow')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Clear filters' }));
    expect(where()).toBe('/erp/workflow');
    const search = screen.getByRole('searchbox', { name: 'Search workflows' });
    expect((search as HTMLInputElement).value).toBe('');
    expect(document.activeElement).toBe(search);
  });

  it('prints the search and the state filter with the list', () => {
    mocks.rows = [ROW];
    renderPage('/erp/workflow?q=invoice&state=off');
    expect(screen.getByRole('group', { name: 'Find workflows' }).getAttribute('data-print')).toBe(
      'params',
    );
    const search = screen.getByRole('searchbox', { name: 'Search workflows' });
    expect(search.closest('[data-print-text]')?.getAttribute('data-print-text')).toBe(
      'Search: “invoice”',
    );
  });

  it('names the state filter when it alone hides every workflow', () => {
    mocks.rows = [ROW];
    renderPage('/erp/workflow?state=off');
    expect(screen.getByText('No workflow matches this filter')).toBeTruthy();
    expect(screen.getByText('Try a different search or clear the filters.')).toBeTruthy();
  });

  it('marks a workflow whose version waits for approval, and leads to where it is decided', () => {
    mocks.rows = [ROW, { ...ORDERS, enabled: true }];
    mocks.waiting = [{ workflowId: 'w3' }, { workflowId: 'gone' }];
    renderPage();
    expect(within(row('w3')).getByText('Waits for approval')).toBeTruthy();
    expect(within(row('w1')).queryByText('Waits for approval')).toBeNull();
    expect(screen.getByText('A version of a workflow waits for approval')).toBeTruthy();
    expect(screen.getByRole('link', { name: 'See what waits' }).getAttribute('href')).toBe(
      '/erp/workflow/logic-changes',
    );
  });

  it('combines trigger, owner and review filters and clears them from the URL', () => {
    mocks.rows = [ROW, { ...ORDERS, ownerName: 'Dina' }, BY_HAND];
    mocks.waiting = [{ workflowId: 'w3' }];
    renderPage();
    fireEvent.click(screen.getByRole('button', { name: 'Filters' }));
    fireEvent.change(screen.getByLabelText('Starts'), { target: { value: 'record' } });
    fireEvent.change(screen.getByLabelText('Owner'), { target: { value: 'Dina' } });
    fireEvent.change(screen.getByLabelText('Review'), { target: { value: 'waiting' } });
    expect(shownIds()).toEqual(['w3']);
    expect(where()).toContain('attention=waiting');
    fireEvent.change(screen.getByLabelText('Owner'), { target: { value: 'Sara' } });
    fireEvent.click(screen.getByRole('button', { name: 'Clear filters' }));
    expect(shownIds()).toHaveLength(3);
    expect(where()).toBe('/erp/workflow');
  });

  it('cancels a delete when the workflow changes before confirmation', () => {
    mocks.rows = [ROW];
    const again = renderPage();
    fireEvent.click(screen.getByRole('button', { name: 'Delete Invoice reminders' }));
    expect(screen.getByRole('alertdialog')).toBeTruthy();
    mocks.rows = [{ ...ROW, updatedAt: '2026-12-01T10:00:00Z' }];
    again();
    expect(screen.queryByRole('alertdialog')).toBeNull();
    expect(mocks.deleteWorkflow).not.toHaveBeenCalled();
  });

  it('says when the waiting versions could not be read, and keeps the list', () => {
    mocks.rows = [ROW];
    const again = renderPage();
    expect(screen.queryByText(/for approval/)).toBeNull();
    mocks.waitingError = 'The network is down';
    again();
    expect(document.body.textContent).toContain('the versions that wait for approval');
    expect(shownIds()).toEqual(['w1']);
  });

  it('filters as the search is typed and writes it to the URL once typing rests', async () => {
    mocks.rows = [ROW, OTHER];
    renderPage();
    const search = screen.getByRole('searchbox', { name: 'Search workflows' });
    fireEvent.change(search, { target: { value: 'low' } });
    expect((search as HTMLInputElement).value).toBe('low');
    expect(screen.getByText('Showing 1 of 2 workflows')).toBeTruthy();
    expect(where()).toBe('/erp/workflow');
    await waitFor(() => expect(where()).toBe('/erp/workflow?q=low'));
  });

  it('keeps the rows when a refresh fails, and says so without taking focus', () => {
    mocks.rows = [ROW];
    mocks.error = 'Offline';
    renderPage();
    const notice = screen.getByText('Could not load the latest workflows. Offline').closest('p');
    if (!notice) throw new Error('no refresh notice');
    expect(notice.getAttribute('role')).toBe('status');
    expect(document.activeElement).toBe(document.body);
    expect(screen.getByRole('table', { name: 'Workflows' }).textContent).toContain(
      'Invoice reminders',
    );
    fireEvent.click(within(notice).getByRole('button', { name: 'Try again' }));
    expect(mocks.reload).toHaveBeenCalled();
  });

  it('sorts by name from the column header and keeps the order in the URL', () => {
    mocks.rows = [ROW, OTHER];
    renderPage();
    fireEvent.click(screen.getByRole('button', { name: /^Name/ }));
    expect(where()).toBe('/erp/workflow?sort=name');
    const header = screen.getByRole('columnheader', { name: /Name/ });
    expect(header.getAttribute('aria-sort')).toBe('ascending');
    expect(shownIds()).toEqual(['w1', 'w2']);
    fireEvent.click(screen.getByRole('button', { name: /^Name/ }));
    expect(where()).toBe('/erp/workflow?sort=-name');
    expect(shownIds()).toEqual(['w2', 'w1']);
  });

  it('keeps the first-run empty state when there are no workflows at all', () => {
    mocks.rows = [];
    renderPage();
    expect(screen.getByText('Create your first workflow')).toBeTruthy();
    expect(screen.getByRole('link', { name: 'Start from a template' })).toBeTruthy();
  });

  it('shows a failed first read as a card with a retry', () => {
    mocks.error = 'Offline';
    renderPage();
    const alert = screen.getByRole('alert');
    expect(alert.textContent).toContain('Workflows could not be loaded');
    // Nobody knows how many there are.
    expect(screen.getByRole('group', { name: 'Workflow state' }).textContent).not.toMatch(/\d/);
    fireEvent.click(within(alert).getByRole('button', { name: 'Try again' }));
    expect(mocks.reload).toHaveBeenCalled();
  });

  it('names the n shortcut and opens a workflow with j and Enter', () => {
    mocks.rows = [ROW, OTHER];
    renderPage();
    expect(
      screen.getByRole('button', { name: 'New workflow' }).getAttribute('aria-keyshortcuts'),
    ).toBe('n');
    fireEvent.keyDown(document.body, { key: 'j' });
    fireEvent.keyDown(document.body, { key: 'j' });
    const active = screen.getByRole('table').querySelector('tr[data-active="true"]');
    expect(active?.getAttribute('data-row-key')).toBe('w2');
    fireEvent.keyDown(document.body, { key: 'Enter' });
    expect(where()).toBe('/erp/workflow/canvas/w2');
  });

  it('moves focus to the next workflow once a deleted one leaves the list', async () => {
    mocks.rows = [ROW, OTHER];
    mocks.deleteWorkflow.mockResolvedValue(undefined);
    const rerender = renderPage();
    const remove = screen.getByRole('button', { name: 'Delete Invoice reminders' });
    remove.focus();
    fireEvent.click(remove);
    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: 'Delete workflow' }));
    });
    expect(mocks.deleteWorkflow).toHaveBeenCalledWith('w1');
    mocks.rows = [OTHER];
    rerender();
    expect(document.activeElement?.getAttribute('data-row-key')).toBe('w2');
  });

  // An editor collaborator may change a workflow, but every sharing change is refused to them.
  it('offers Share only on the workflows the caller may share', () => {
    mocks.rows = [ROW, { ...OTHER, canShare: false }];
    renderPage();
    expect(screen.getByRole('button', { name: 'Share Invoice reminders' })).toBeTruthy();
    expect(screen.queryByRole('button', { name: 'Share Low stock alert' })).toBeNull();
    expect(screen.getByRole('button', { name: 'Delete Low stock alert' })).toBeTruthy();
  });
});

describe('the switch of a workflow', () => {
  const turnOn = async () => {
    mocks.rows = [OTHER];
    mocks.catalog = {
      ...CATALOG,
      decisionTables: [{ id: 't-1', name: 'Discounts' }],
    } as unknown as AutomationCatalog;
    renderPage();
    await act(async () => {
      fireEvent.click(screen.getByRole('switch', { name: 'Low stock alert runs by itself' }));
    });
  };

  it('says what a workflow that is now on still needs, by name, and leads to it', async () => {
    mocks.setWorkflowEnabled.mockResolvedValue({
      enabled: true,
      updatedAt: 'v2',
      issues: [
        {
          nodeId: 'n1',
          severity: 'warning',
          code: 'decision_table_unpublished',
          field: 'tableId',
          message: 'this decision table is not published yet; publish it in Logic Studio',
          params: { tableId: 't-1' },
        },
      ],
    });
    await turnOn();
    const [message, tone, action] = mocks.toast.mock.calls[0]!;
    expect(message).toMatch(
      /^Low stock alert is now on\. One issue needs attention: “Discounts” is not published yet/,
    );
    expect(tone).toBe('warn');
    act(() => action?.onClick());
    expect(where()).toBe('/erp/workflow/canvas/w2');
  });

  it('says only that it is on when nothing is wrong', async () => {
    mocks.setWorkflowEnabled.mockResolvedValue({ enabled: true, updatedAt: 'v2', issues: [] });
    await turnOn();
    expect(mocks.toast).toHaveBeenCalledWith(
      expect.stringMatching(/^Low stock alert is now on\./),
      'success',
    );
  });
});

describe('a new workflow', () => {
  const sheet = () => within(screen.getByRole('dialog', { name: 'New workflow' }));

  it('asks for its name and its start before anything is stored, then opens it', async () => {
    mocks.catalog = CATALOG;
    mocks.rows = [ROW];
    let answer: (doc: { readonly id: string }) => void = () => undefined;
    mocks.createWorkflow.mockReturnValue(
      new Promise((resolve) => {
        answer = resolve;
      }),
    );
    renderPage();
    fireEvent.click(screen.getByRole('button', { name: 'New workflow' }));
    expect(mocks.createWorkflow).not.toHaveBeenCalled();
    const unnamed = sheet().getByRole('button', { name: 'Create workflow' });
    unnamed.focus();
    fireEvent.click(unnamed);
    expect(sheet().getByText('Enter a name for the workflow')).toBeTruthy();
    expect(document.activeElement).toBe(sheet().getByRole('textbox', { name: /^Name/ }));
    expect(mocks.createWorkflow).not.toHaveBeenCalled();

    fireEvent.change(sheet().getByRole('textbox', { name: /^Name/ }), {
      target: { value: ' Nightly report ' },
    });
    fireEvent.change(sheet().getByRole('combobox', { name: 'Starts' }), {
      target: { value: 'schedule' },
    });
    expect(sheet().getByText('Every day at 08:00.')).toBeTruthy();
    const create = sheet().getByRole('button', { name: 'Create workflow' });
    fireEvent.click(create);
    expect(create.getAttribute('aria-busy')).toBe('true');
    fireEvent.click(create);
    expect(mocks.createWorkflow).toHaveBeenCalledTimes(1);
    const [name, graph, tags] = mocks.createWorkflow.mock.calls[0] ?? [];
    expect(name).toBe('Nightly report');
    expect(graph.nodes).toHaveLength(1);
    expect(tags).toEqual([]);
    await act(async () => {
      answer({ id: 'w9' });
    });
    expect(where()).toBe('/erp/workflow/canvas/w9');
  });

  it('is asked for by a link, with the record and the event chosen, once', async () => {
    mocks.catalog = CATALOG;
    mocks.rows = [ROW];
    renderPage('/erp/workflow?new=SalesOrder&on=entity.archived&state=on');
    expect(sheet().getByText('When a sales order is archived.')).toBeTruthy();
    expect(where()).toBe('/erp/workflow?state=on');
    fireEvent.click(sheet().getByRole('button', { name: 'Cancel' }));
    expect(screen.queryByRole('dialog')).toBeNull();
  });

  it('opens on an event about no record, and on no choice at all', () => {
    mocks.catalog = CATALOG;
    mocks.rows = [ROW];
    renderPage('/erp/workflow?new=1&on=pos.session.opened');
    expect(sheet().getByText('When a till is opened.')).toBeTruthy();
    cleanup();
    renderPage('/erp/workflow?new=1');
    expect(sheet().getByText('When a record is created.')).toBeTruthy();
  });

  it('is not offered to somebody who may not create one, and a link to it opens nothing', () => {
    mocks.denied.add('workflows:create');
    mocks.rows = [ROW];
    renderPage('/erp/workflow?new=SalesOrder');
    expect(screen.queryByRole('dialog')).toBeNull();
    expect(screen.queryByRole('button', { name: 'New workflow' })).toBeNull();
    expect(where()).toBe('/erp/workflow');
  });

  it('keeps what was typed when the server refuses it', async () => {
    mocks.catalog = CATALOG;
    mocks.rows = [ROW];
    mocks.createWorkflow.mockRejectedValue(new Error('The company has no room for more'));
    renderPage('/erp/workflow?new=1');
    fireEvent.change(sheet().getByRole('textbox', { name: /^Name/ }), {
      target: { value: 'Follow up' },
    });
    await act(async () => {
      fireEvent.click(sheet().getByRole('button', { name: 'Create workflow' }));
    });
    expect(where()).toBe('/erp/workflow');
    expect(sheet().getByRole('textbox', { name: /^Name/ })).toHaveProperty('value', 'Follow up');
    expect(sheet().getByRole('button', { name: 'Create workflow' }).getAttribute('aria-busy')).toBe(
      null,
    );
  });
});

describe('running a workflow from the list', () => {
  it('offers it only for a workflow that is on and that people start', () => {
    mocks.rows = [BY_HAND, { ...BY_HAND, id: 'w6', name: 'Turned off', enabled: false }, ORDERS];
    renderPage();
    expect(screen.getByRole('button', { name: 'Run Chase an invoice now' })).toBeTruthy();
    expect(screen.queryByRole('button', { name: 'Run Turned off now' })).toBeNull();
    expect(screen.queryByRole('button', { name: 'Run Large orders now' })).toBeNull();
    cleanup();
    mocks.denied.add('workflows:manage');
    renderPage();
    expect(screen.queryByRole('button', { name: 'Run Chase an invoice now' })).toBeNull();
  });

  it('asks which record it is for and starts it for that one', async () => {
    mocks.rows = [BY_HAND];
    mocks.startRun.mockResolvedValue({ id: 'run-9' });
    renderPage();
    fireEvent.click(screen.getByRole('button', { name: 'Run Chase an invoice now' }));
    const dialog = within(screen.getByRole('dialog', { name: 'Run “Chase an invoice”' }));
    expect(dialog.getByRole('button', { name: 'Run now' })).toHaveProperty('disabled', true);
    const invoice = dialog.getByRole('textbox', { name: 'Invoice' });
    expect(document.activeElement).toBe(invoice);
    fireEvent.change(invoice, { target: { value: 'inv-9' } });
    await act(async () => {
      fireEvent.click(dialog.getByRole('button', { name: 'Run now' }));
    });
    expect(mocks.startRun).toHaveBeenCalledWith('w5', { entityType: 'Invoice', entityId: 'inv-9' });
    expect(screen.queryByRole('dialog')).toBeNull();
  });

  it('asks once more before a workflow about no record runs', async () => {
    mocks.rows = [{ ...BY_HAND, name: 'Send the report', tags: [] }];
    mocks.startRun.mockResolvedValue({ id: 'run-9' });
    renderPage();
    fireEvent.click(screen.getByRole('button', { name: 'Run Send the report now' }));
    expect(mocks.startRun).not.toHaveBeenCalled();
    const dialog = within(screen.getByRole('alertdialog', { name: 'Run “Send the report” now?' }));
    await act(async () => {
      fireEvent.click(dialog.getByRole('button', { name: 'Run now' }));
    });
    expect(mocks.startRun).toHaveBeenCalledWith('w5', {});
  });
});
