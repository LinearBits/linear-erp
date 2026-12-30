// @vitest-environment happy-dom
import type { ReactNode } from 'react';
import { act, cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { MemoryRouter, Route, Routes } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';
import type { PlatformModule } from '@linearbits/sdk';
import type { AutomationCatalog } from '../lib/automationCatalog';
import type { RunStepRecord, WorkflowRun } from '../lib/runs';

const mocks = vi.hoisted(() => ({
  run: undefined as WorkflowRun | undefined,
  error: null as string | null,
  reload: vi.fn(),
  catalog: undefined as AutomationCatalog | undefined,
  people: new Map<string, string>(),
  denied: new Set<string>(),
  retryRun: vi.fn(),
  cancelRun: vi.fn(),
}));

vi.mock('@erp-platform/api/useErpResource', () => ({
  invalidateErpResources: vi.fn(),
  useErpResource: (key: string | null) => {
    const own = key?.startsWith('workflow:runs:run:') ?? false;
    return {
      data: own ? mocks.run : key === 'workflow:automation-catalog' ? mocks.catalog : undefined,
      error: own ? mocks.error : null,
      errorStatus: null,
      loading: false,
      reload: mocks.reload,
      updatedAt: own && mocks.run ? Date.now() - 180_000 : null,
    };
  },
}));
vi.mock('../lib/runs', async (importOriginal) => ({
  ...(await importOriginal<typeof import('../lib/runs')>()),
  retryRun: mocks.retryRun,
  cancelRun: mocks.cancelRun,
}));
vi.mock('../components/usePeopleNames', () => ({ usePeopleNames: () => mocks.people }));
vi.mock('@erp/hooks/useErpSession', () => ({
  useErpCan: () => (permission: string) => !mocks.denied.has(permission),
}));
vi.mock('@erp/components/ErpPage', () => ({
  ErpPage: ({
    title,
    description,
    actions,
    children,
  }: {
    readonly title: string;
    readonly description?: string;
    readonly actions?: ReactNode;
    readonly children: ReactNode;
  }) => (
    <section aria-label={title}>
      <p>{description}</p>
      <div>{actions}</div>
      {children}
    </section>
  ),
}));

import { ErpRegistryContext } from '@erp/components/registryContext';
import RunDetailPage from './RunDetailPage';

const STEP: RunStepRecord = {
  nodeId: 'n1',
  status: 'error',
  error: 'The mail server refused the message',
  errorCode: 'node_failed',
  errorParams: {},
  skipReason: '',
  attempt: 1,
  inputs: { to: 'ana@example.com' },
  outputs: null,
  startedAt: '2026-11-30T09:00:01Z',
  endedAt: '2026-11-30T09:00:02Z',
  durationMs: 1000,
  itemCount: 0,
  warnings: [],
  reusedFrom: '',
};

const RUN: WorkflowRun = {
  id: 'r1',
  workflowId: 'w1',
  workflowName: 'Invoice reminders',
  status: 'error',
  error: 'A step failed',
  mode: 'manual',
  retryOf: '',
  startedAt: '2026-11-30T09:00:00Z',
  endedAt: '2026-11-30T09:00:04Z',
  createdAt: '2026-11-30T09:00:00Z',
  entityType: '',
  entityId: '',
  entityName: '',
  trigger: 'manual',
  startedBy: '',
  parameters: null,
  dataHidden: '',
  steps: [STEP],
  definition: [],
};

const CATALOG: AutomationCatalog = {
  stepTypes: { 'logic:custom.score': { name: 'Score the order', description: '' } },
  entities: [],
  actions: [],
  triggers: [],
  rules: [
    {
      key: 'custom.tier',
      title: 'Customer tier',
      description: '',
      module: 'sales',
      moduleEnabled: true,
      kind: 'logic',
      representation: 'table',
      source: 'company',
      published: true,
      hasUnpublishedChanges: false,
      asks: [],
      answers: [{ name: 'tier', label: 'Tier' }],
      entities: [],
    },
  ],
  decisionTables: [
    {
      id: 'dt-custom-1',
      logicKey: 'custom.carrier',
      name: 'Carriers',
      description: '',
      draftStatus: 'draft',
      published: false,
      hasUnpublishedChanges: true,
      isCustom: true,
      publishedRevisionId: '',
      version: null,
      inputs: [],
      outputs: [{ field: 'carrier', name: 'Carrier' }],
      updatedAt: '',
    },
  ],
  edgeFunctions: [],
  modules: {},
  generatedAt: '',
};

const MODULES = [
  {
    id: 'sales',
    title: 'Sales',
    backendModules: ['sales'],
    entities: [{ id: 'orders', entity: 'SalesOrder', resource: 'sales_orders' }],
  },
] as unknown as readonly PlatformModule[];

function renderPage(search = '', state?: { readonly runSearch: string }) {
  const page = () => (
    <ErpRegistryContext.Provider
      value={{ modules: MODULES, enabledModules: undefined, can: () => true }}
    >
      <MemoryRouter initialEntries={[{ pathname: '/erp/workflow/executions/r1', search, state }]}>
        <Routes>
          <Route path="/erp/workflow/executions/:runId" element={<RunDetailPage />} />
        </Routes>
      </MemoryRouter>
    </ErpRegistryContext.Provider>
  );
  const view = render(page());
  return () => view.rerender(page());
}

afterEach(() => {
  cleanup();
  mocks.run = undefined;
  mocks.error = null;
  mocks.catalog = undefined;
  mocks.people = new Map();
  mocks.denied.clear();
  mocks.reload.mockClear();
  mocks.retryRun.mockReset();
  mocks.cancelRun.mockReset();
  vi.restoreAllMocks();
});

describe('RunDetailPage', () => {
  it('filters steps by failures, warnings, waiting and done without changing the run totals', () => {
    mocks.run = {
      ...RUN,
      steps: [
        STEP,
        {
          ...STEP,
          nodeId: 'n2',
          status: 'completed',
          error: '',
          warnings: [{ code: 'missing_field', input: 'message', read: 'entity.due_date' }],
        },
        { ...STEP, nodeId: 'n3', status: 'waiting', error: '' },
        { ...STEP, nodeId: 'n4', status: 'completed', error: '' },
      ],
    };
    renderPage();
    const list = () => within(screen.getByRole('list', { name: 'Steps of the run' }));
    const filter = (name: RegExp) => fireEvent.click(screen.getByRole('button', { name }));
    filter(/Needs attention/);
    expect(
      list()
        .getAllByRole('heading')
        .map((item) => item.textContent),
    ).toEqual(['n1', 'n2']);
    filter(/Waiting/);
    expect(list().getByRole('heading').textContent).toBe('n3');
    filter(/Done/);
    expect(
      list()
        .getAllByRole('heading')
        .map((item) => item.textContent),
    ).toEqual(['n2', 'n4']);
    expect(screen.getByText('2 of 4')).toBeTruthy();
  });

  it('jumps from the timeline to the exact attempt and reports the actual failed attempt', async () => {
    mocks.run = {
      ...RUN,
      steps: [
        { ...STEP, status: 'completed', error: '' },
        { ...STEP, attempt: 2 },
      ],
    };
    renderPage('?steps=done');
    const alert = screen.getByRole('alert', { name: 'What went wrong' });
    expect(alert.textContent).toContain('The mail server refused the message');
    const timeline = within(screen.getByRole('list', { name: 'When each step ran' }));
    fireEvent.click(timeline.getAllByRole('button')[1]!);
    const list = within(screen.getByRole('list', { name: 'Steps of the run' }));
    await waitFor(() => expect(document.activeElement).toBe(list.getAllByRole('heading')[1]));
    expect(document.activeElement?.getAttribute('aria-current')).toBe('step');
  });

  it('copies a link to one attempt and opens that step from the link', async () => {
    mocks.run = { ...RUN, steps: [STEP, { ...STEP, attempt: 2 }] };
    const write = vi.spyOn(navigator.clipboard, 'writeText').mockResolvedValue(undefined);
    renderPage('?step=n1%232');
    const list = within(screen.getByRole('list', { name: 'Steps of the run' }));
    expect(document.activeElement).toBe(list.getAllByRole('heading')[1]);
    fireEvent.click(list.getByRole('button', { name: 'Copy link to n1, attempt 2' }));
    await waitFor(() =>
      expect(write).toHaveBeenCalledWith(
        new URL('/erp/workflow/executions/r1?step=n1%232', window.location.href).href,
      ),
    );
  });

  it('shows the run, its times as dates, its steps, and when it was read', () => {
    mocks.run = RUN;
    renderPage();
    const page = screen.getByRole('region', { name: 'Invoice reminders' });
    expect(page.textContent).toContain('The mail server refused the message');
    const facts = screen.getByRole('list', { name: 'Steps of the run' });
    expect(facts.querySelector('time')?.getAttribute('dateTime')).toBe('2026-11-30T09:00:01.000Z');
    expect(page.querySelectorAll('dd time')).toHaveLength(2);
    expect(page.textContent).toMatch(/Updated 3 min/);
    expect(screen.getByRole('button', { name: 'Retry from failed step' })).toBeTruthy();
  });

  it('says the run has not started when its start time is not a date', () => {
    mocks.run = { ...RUN, startedAt: 'soon', createdAt: '' };
    renderPage();
    expect(screen.getByText('Not started yet.')).toBeTruthy();
  });

  it('asks before cancelling a live run, with a way back that is not another Cancel', () => {
    mocks.run = { ...RUN, status: 'executing', error: '', endedAt: '' };
    renderPage();
    fireEvent.click(screen.getByRole('button', { name: 'Cancel run' }));
    const dialog = screen.getByRole('alertdialog', { name: 'Cancel this run?' });
    expect(within(dialog).queryByRole('button', { name: 'Cancel' })).toBeNull();
    fireEvent.click(within(dialog).getByRole('button', { name: 'Keep running' }));
    expect(screen.queryByRole('alertdialog')).toBeNull();
  });

  it('hands focus to Retry once the cancelled run reloads without its Cancel run button', async () => {
    mocks.run = { ...RUN, status: 'executing', error: '', endedAt: '' };
    mocks.cancelRun.mockResolvedValue(true);
    const rerender = renderPage();
    const cancel = screen.getByRole('button', { name: 'Cancel run' });
    cancel.focus();
    fireEvent.click(cancel);
    const dialog = screen.getByRole('alertdialog', { name: 'Cancel this run?' });
    await act(async () => {
      fireEvent.click(within(dialog).getByRole('button', { name: 'Cancel run' }));
    });
    expect(mocks.cancelRun).toHaveBeenCalledWith('r1');
    expect(screen.queryByRole('alertdialog')).toBeNull();
    mocks.run = { ...RUN, status: 'cancelled', error: '' };
    rerender();
    expect(screen.queryByRole('button', { name: 'Cancel run' })).toBeNull();
    expect(document.activeElement).toBe(screen.getByRole('button', { name: 'Retry' }));
  });

  it('names who started it and links to the record it was about and to its other runs', () => {
    mocks.people = new Map([['user-1', 'Sara Ali']]);
    mocks.run = {
      ...RUN,
      startedBy: 'user-1',
      entityType: 'SalesOrder',
      entityId: 'so-1',
      entityName: 'SO-1',
    };
    renderPage();
    expect(screen.getByText('Sara Ali')).toBeTruthy();
    expect(screen.getByRole('link', { name: 'SO-1' }).getAttribute('href')).toBe(
      '/erp/sales/orders?record=so-1',
    );
    expect(
      screen.getByRole('link', { name: 'All runs for this record' }).getAttribute('href'),
    ).toBe('/erp/workflow/executions?record=SalesOrder&id=so-1');
    expect(screen.getByRole('region', { name: 'Invoice reminders' }).textContent).toContain(
      'for SO-1.',
    );
  });

  it('never shows the id of a person whose name the viewer may not see', () => {
    mocks.run = { ...RUN, startedBy: 'user-1' };
    renderPage();
    expect(document.body.textContent).not.toContain('user-1');
    expect(screen.getByText('Started by hand')).toBeTruthy();
  });

  it('says where a run stopped, why, what to do, and leads to the step', () => {
    mocks.run = {
      ...RUN,
      steps: [
        {
          ...STEP,
          error: 'approverRole is required',
          errorCode: 'required_input_missing',
          errorParams: { input: 'approverRole' },
        },
      ],
      definition: [
        {
          id: 'n1',
          name: 'Ask the manager',
          type: 'workflow-request-approval',
          position: { x: 0, y: 0 },
          inputs: [{ name: 'title', type: 'string', value: 'Fine?' }],
        },
      ],
    };
    renderPage();
    const alert = screen.getByRole('alert', { name: 'What went wrong' });
    expect(alert.textContent).toContain('It stopped at “Ask the manager”');
    expect(alert.textContent).toContain('“Role” was empty.');
    expect(alert.textContent).toContain('“Retry from failed step” keeps what already worked.');
    expect(
      within(alert).getByRole('link', { name: 'Open the step to correct it' }).getAttribute('href'),
    ).toBe('/erp/workflow/canvas/w1?step=n1');
  });

  it('does not tell somebody to retry who may not', () => {
    mocks.denied.add('workflows:manage');
    mocks.run = RUN;
    renderPage();
    const alert = screen.getByRole('alert', { name: 'What went wrong' });
    expect(alert.textContent).not.toContain('Retry');
    expect(screen.queryByRole('button', { name: /Retry/ })).toBeNull();
  });

  it('offers no retry half way for a run an event started', () => {
    mocks.run = { ...RUN, mode: 'event', trigger: 'invoice.paid' };
    renderPage();
    expect(screen.queryByRole('button', { name: 'Retry from failed step' })).toBeNull();
    expect(screen.getByRole('button', { name: 'Retry' })).toBeTruthy();
    expect(screen.getByText('When an invoice is paid')).toBeTruthy();
  });

  it('offers only a full retry when the run failed before reaching a step', () => {
    mocks.run = { ...RUN, steps: [] };
    renderPage();
    expect(screen.queryByRole('button', { name: 'Retry from failed step' })).toBeNull();
    expect(screen.getByRole('button', { name: 'Retry' })).toBeTruthy();
  });

  it('returns to the filtered list of runs', () => {
    mocks.run = RUN;
    renderPage('', { runSearch: '?status=error&page=2' });
    expect(screen.getByRole('link', { name: 'Back to runs' }).getAttribute('href')).toBe(
      '/erp/workflow/executions?status=error&page=2',
    );
  });

  it('says what a step waits for and where it is decided', () => {
    mocks.people = new Map([['user-2', 'Omar Said']]);
    mocks.run = {
      ...RUN,
      status: 'waiting',
      error: '',
      endedAt: '',
      steps: [
        {
          ...STEP,
          status: 'waiting',
          error: '',
          errorCode: '',
          outputs: { waitingFor: 'approval', approverType: 'user', approver: 'user-2' },
        },
      ],
      definition: [
        {
          id: 'n1',
          name: 'Ask Omar',
          type: 'workflow-request-approval',
          position: { x: 0, y: 0 },
          inputs: [],
        },
      ],
    };
    renderPage();
    const steps = screen.getByRole('list', { name: 'Steps of the run' });
    expect(steps.textContent).toContain('Waits for a decision');
    expect(steps.textContent).toContain('Omar Said decides.');
    expect(
      within(steps).getByRole('link', { name: 'Open the approvals inbox' }).getAttribute('href'),
    ).toBe('/erp/operations/inbox');
  });

  it('shows what a rule decided under its own name, with the way it was decided', () => {
    mocks.catalog = CATALOG;
    mocks.run = {
      ...RUN,
      status: 'completed',
      error: '',
      steps: [
        {
          ...STEP,
          status: 'completed',
          error: '',
          errorCode: '',
          outputs: {
            output: { tier: 'gold' },
            source: 'company',
            revision: 3,
            trace: { ruleKey: 'custom.tier', source: 'company' },
          },
        },
      ],
      definition: [
        {
          id: 'n1',
          name: 'Which tier',
          type: 'business-rule',
          position: { x: 0, y: 0 },
          inputs: [{ name: 'ruleKey', type: 'string', value: 'custom.tier' }],
        },
      ],
    };
    renderPage();
    const steps = screen.getByRole('list', { name: 'Steps of the run' });
    expect(steps.textContent).toContain('Tier: Gold');
    expect(within(steps).getByRole('link', { name: 'Customer tier' }).getAttribute('href')).toBe(
      '/erp/workflow/logic-studio?rule=custom.tier',
    );
    const shown = steps.cloneNode(true) as HTMLElement;
    for (const part of shown.querySelectorAll('details')) part.remove();
    expect(shown.textContent).not.toContain('custom.tier');
  });

  it('shows how a table decided, whose draft it was, and no id of it', () => {
    mocks.catalog = CATALOG;
    const dtStep: RunStepRecord = {
      ...STEP,
      nodeId: 'dt-step',
      status: 'completed',
      error: '',
      errorCode: '',
      outputs: {
        output: { carrier: 'express' },
        trace: {
          tableId: 'dt-custom-1',
          source: 'draft',
          duration: '48µs',
          steps: [
            {
              nodeId: 'dt_node',
              name: 'Shipping tier',
              type: 'decisionTableNode',
              order: 1,
              matchedRules: ['rule_express'],
              output: { carrier: 'express' },
            },
          ],
        },
      },
    };
    mocks.run = {
      ...RUN,
      status: 'completed',
      error: '',
      mode: 'test',
      steps: [dtStep],
      definition: [
        {
          id: 'dt-step',
          name: 'Choose carrier',
          type: 'decision-table',
          position: { x: 0, y: 0 },
          inputs: [{ name: 'tableId', type: 'string', value: 'dt-custom-1' }],
        },
      ],
    };
    renderPage();
    const steps = screen.getByRole('list', { name: 'Steps of the run' });
    expect(steps.textContent).toContain(
      'Decided by the table “Carriers”, the draft, to try it out',
    );
    expect(steps.textContent).toContain('Carrier: Express');
    expect(within(steps).getByText('How it was decided')).toBeTruthy();
    expect(steps.querySelector('details')?.textContent).toContain('Shipping tier');
  });

  it('says that a field a step read was not there', () => {
    mocks.run = {
      ...RUN,
      status: 'completed',
      error: '',
      steps: [
        {
          ...STEP,
          status: 'completed',
          error: '',
          errorCode: '',
          warnings: [{ code: 'missing_field', input: 'message', read: 'entity.due_date' }],
        },
      ],
      definition: [
        {
          id: 'n1',
          name: 'Tell them',
          type: 'erp-send-notification',
          position: { x: 0, y: 0 },
          inputs: [],
        },
      ],
    };
    renderPage();
    expect(
      screen.getByText('‹Due date› was not there, so “Message” was left blank there.'),
    ).toBeTruthy();
  });

  it('keeps ids and data in the parts for developers', () => {
    mocks.run = { ...RUN, parameters: { invoiceId: 'inv-9' } };
    renderPage();
    const developers = screen.getByRole('heading', { name: 'For developers' }).closest('section');
    if (!developers) throw new Error('no part for developers');
    expect(developers.textContent).toContain('inv-9');
    expect(within(developers).getByRole('button', { name: 'Copy id' })).toBeTruthy();
    const details = screen.getByText('Data, for developers').closest('details');
    expect(details?.open).toBe(false);
    fireEvent.click(screen.getByRole('switch', { name: 'Show the data of every step' }));
    expect(screen.getByText('Data, for developers').closest('details')?.open).toBe(true);
  });

  it('keeps Retry focused and busy while the retry starts', async () => {
    mocks.run = RUN;
    mocks.retryRun.mockReturnValue(new Promise(() => undefined));
    renderPage();
    const retry = screen.getByRole('button', { name: 'Retry' });
    retry.focus();
    await act(async () => {
      fireEvent.click(retry);
    });
    expect(mocks.retryRun).toHaveBeenCalledWith('r1', 'start');
    const busy = screen.getByRole('button', { name: /Retrying/ });
    expect(busy.hasAttribute('disabled')).toBe(false);
    expect(busy.getAttribute('aria-busy')).toBe('true');
    expect(document.activeElement).toBe(busy);
    expect(
      screen.getByRole('button', { name: 'Retry from failed step' }).hasAttribute('disabled'),
    ).toBe(true);
  });

  it.each([
    ['executing', 2000],
    ['paused', 60_000],
  ])('reads a run that is %s again after %i ms', async (status, wait) => {
    vi.useFakeTimers();
    try {
      mocks.run = { ...RUN, status, error: '', endedAt: '' };
      renderPage();
      await act(() => vi.advanceTimersByTimeAsync(wait - 100));
      expect(mocks.reload).not.toHaveBeenCalled();
      await act(() => vi.advanceTimersByTimeAsync(200));
      expect(mocks.reload).toHaveBeenCalledTimes(1);
    } finally {
      vi.useRealTimers();
    }
  });

  it('offers a retry when the run cannot be read', () => {
    mocks.error = 'Offline';
    renderPage();
    const alert = screen.getByRole('alert');
    expect(alert.textContent).toContain('This run could not be opened');
    fireEvent.click(within(alert).getByRole('button', { name: 'Try again' }));
    expect(mocks.reload).toHaveBeenCalled();
  });
});
