import { useEffect, type ReactNode } from 'react';
import { act, fireEvent, render, screen, within } from '@testing-library/react';
import {
  MemoryRouter,
  Route,
  Routes,
  useLocation,
  useNavigate,
  type InitialEntry,
} from 'react-router-dom';
import { vi } from 'vitest';
import { LeaveGuard } from '@erp/components/UnsavedChanges';
import type { AutomationChangeEvent } from '@erp/hooks/automationSync';
import { ErpApiError } from '@erp-platform/api/http';
import { connectErpWorkspace, resetErpSessionForTests } from '@erp-platform/api/session';
import { resetErpResourcesForTests } from '@erp-platform/api/useErpResource';

/**
 * Stands in for the server behind the pages of the business rules. A test says
 * what each call answers; a call it does not answer fails as a missing record
 * does, and every call is kept. Import it before the page it is for.
 */

type Body = Readonly<Record<string, unknown>>;
type Answer = (body: Body) => unknown;
type Listener = (event: AutomationChangeEvent) => void;

const state = vi.hoisted(() => ({
  answers: new Map<string, Answer>(),
  calls: [] as { readonly name: string; readonly body: Body }[],
  denied: new Set<string>(),
  listeners: new Set<Listener>(),
  toast: vi.fn<(message: string, tone: string) => void>(),
}));

/** What a page said when something was done or failed. */
export const { toast } = state;

const ROOT = '/api/v1/workflow/tenants/t1';

async function ask(name: string, body: unknown = {}): Promise<unknown> {
  state.calls.push({ name, body: body as Body });
  const answer = state.answers.get(name);
  await Promise.resolve();
  if (!answer) throw new ErpApiError(`Nothing answers ${name}`, 404);
  return answer(body as Body);
}

vi.mock('@erp-platform/api/client', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@erp-platform/api/client')>()),
  erpRequest: async (path: string, options: { method?: string; body?: unknown } = {}) => {
    const method = options.method ?? (options.body === undefined ? 'GET' : 'POST');
    return { data: await ask(`${method} ${path.replace(ROOT, '').split('?')[0]}`, options.body) };
  },
  callErpFunction: (name: string, body: unknown) => ask(name, body),
  listEntities: async (entity: string) => ({ items: await ask(`list ${entity}`), total: 0 }),
  fetchEntitiesById: (entity: string, ids: readonly string[]) => ask(`names ${entity}`, { ids }),
  fetchErpBootstrap: async () => ({
    enabledModules: new Set<string>(),
    companies: [],
    permissions: null,
    role: undefined,
  }),
}));
vi.mock('@erp/hooks/useErpSession', async (importOriginal) => {
  const can = (permission: string | undefined) => !state.denied.has(permission ?? '');
  return {
    ...(await importOriginal<typeof import('@erp/hooks/useErpSession')>()),
    useErpCan: () => can,
  };
});
vi.mock('@erp/hooks/automationSync', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@erp/hooks/automationSync')>()),
  useAutomationChangeSync: (listener?: Listener) =>
    useEffect(() => {
      if (!listener) return undefined;
      state.listeners.add(listener);
      return () => void state.listeners.delete(listener);
    }, [listener]),
}));
vi.mock('@linearbits/sdk/ui', async (importOriginal) => {
  const toaster = { push: state.toast };
  return {
    ...(await importOriginal<typeof import('@linearbits/sdk/ui')>()),
    useToast: () => toaster,
  };
});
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
      <h1>{title}</h1>
      <p>{description}</p>
      <div>{actions}</div>
      {children}
    </section>
  ),
}));
vi.mock('@erp/components/RefPicker', () => ({
  RefPicker: ({
    label,
    value,
    onChange,
  }: {
    readonly label: string;
    readonly value: string;
    readonly onChange: (id: string) => void;
  }) => <input aria-label={label} value={value} onChange={(e) => onChange(e.target.value)} />,
}));

/** Opens the workspace anew, with nothing read yet and every permission. */
export function openWorkspace(): void {
  state.answers.clear();
  state.calls.length = 0;
  state.denied.clear();
  state.toast.mockClear();
  resetErpSessionForTests();
  connectErpWorkspace({ tenantId: 't1', companyId: 'c1' }, 'me');
  resetErpResourcesForTests();
  answers({
    'GET /logic/approval-gate': () => ({ enabled: false, canChange: false }),
    'GET /logic/revisions/pending': () => [],
    'GET /workflows/revisions/pending': () => ({ revisions: [] }),
    'GET /logic/templates': () => ({ templates: [] }),
    'GET /dependencies': () => ({ workflows: [] }),
    'GET /api/v1/auth/me': () => ({ id: 'me' }),
    getMyEmployeeProfile: () => null,
    getWorkflowSettingsInfo: () => ({}),
    'list Role': () => [],
    'names User': () => [
      { id: 'me', full_name: 'Omar Said' },
      { id: 'mona', full_name: 'Mona Adel' },
    ],
  });
}

export function answers(given: Readonly<Record<string, Answer>>): void {
  for (const [name, answer] of Object.entries(given)) state.answers.set(name, answer);
}

export function refuse(...permissions: readonly string[]): void {
  for (const permission of permissions) state.denied.add(permission);
}

export const fails =
  (message: string, status = 503, details?: unknown): Answer =>
  () => {
    throw new ErpApiError(message, status, undefined, details);
  };

/** The names of the calls that change something, in order. */
export const writes = (): readonly string[] =>
  state.calls.map(({ name }) => name).filter((name) => /^(POST|PUT|DELETE) /.test(name));

/** What was sent with the last call of that name. */
export const sent = (name: string): Body | undefined =>
  state.calls.findLast((call) => call.name === name)?.body;

export const callsOf = (name: string): number =>
  state.calls.filter((call) => call.name === name).length;

const goTo: { current: (to: string) => void } = { current: () => undefined };

/** Follows a link from somewhere else on the screen, such as the search. */
export async function follow(to: string): Promise<void> {
  act(() => goTo.current(to));
  await settled();
}

function Address() {
  const { pathname, search, state: carried } = useLocation();
  const navigate = useNavigate();
  goTo.current = (to) => void navigate(to);
  return (
    <>
      <output data-testid="address">{`${pathname}${search}`}</output>
      <output data-testid="carried">{JSON.stringify(carried)}</output>
    </>
  );
}

export const address = (): string => screen.getByTestId('address').textContent;
/** What travelled with the link to where the person is now. */
export const carried = (): unknown =>
  JSON.parse(screen.getByTestId('carried').textContent || 'null');

/** Shows `page` at its path, and nothing where it leads away to. */
export async function show(path: string, page: ReactNode, at: InitialEntry = path): Promise<void> {
  render(
    <MemoryRouter initialEntries={[at]}>
      <LeaveGuard>
        <Routes>
          <Route path={path} element={page} />
          <Route path="*" element={null} />
        </Routes>
        <Address />
      </LeaveGuard>
    </MemoryRouter>,
  );
  await settled();
}

/** Lets what was asked be answered and shown. */
export const settled = (): Promise<void> =>
  act(async () => {
    for (let turn = 0; turn < 8; turn += 1) await Promise.resolve();
  });

/** Somebody else changed something, and the server says so. */
export async function changedElsewhere(kind: AutomationChangeEvent['kind']): Promise<void> {
  act(() => {
    for (const tell of state.listeners) tell({ kind });
  });
  await settled();
}

export async function press(name: string | RegExp, inside?: HTMLElement): Promise<void> {
  const pressed = (inside ? within(inside) : screen).getByRole('button', { name });
  act(() => pressed.focus());
  fireEvent.click(pressed);
  await settled();
}

/** Follows a link on the page. A browser tells what a person does by `window.event`, which happy-dom has not. */
export async function clickLink(name: string | RegExp): Promise<void> {
  const holder = window as unknown as { event: Event | undefined };
  holder.event = new MouseEvent('click');
  fireEvent.click(screen.getByRole('link', { name }));
  holder.event = undefined;
  await settled();
}

export const button = (name: string | RegExp): HTMLButtonElement | null =>
  screen.queryByRole<HTMLButtonElement>('button', { name });

export function type(label: string | RegExp, value: string): void {
  fireEvent.change(screen.getByLabelText(label), { target: { value } });
}

/** Picks a choice from a searchable list by its name. */
export function choose(label: string, option: string | RegExp): void {
  fireEvent.focus(screen.getByRole('combobox', { name: label }));
  fireEvent.click(screen.getByRole('option', { name: option }));
}

/** A decision table as it is stored. A row holds the expressions of its cells, conditions first. */
export function stored(
  id: string,
  name: string,
  inputs: readonly string[],
  outputs: readonly string[],
  rows: readonly (readonly string[])[],
) {
  const column = (side: string) => (field: string, index: number) => ({
    id: `${side}${index}`,
    name: field,
    field,
    type: 'expression',
  });
  const columns = [...inputs.map(column('in')), ...outputs.map(column('out'))];
  return {
    id,
    name,
    version: 1,
    content: {
      nodes: [
        { id: 'request', type: 'inputNode', name: 'Request' },
        {
          id: 'table',
          type: 'decisionTableNode',
          name,
          content: {
            hitPolicy: 'first',
            inputs: columns.slice(0, inputs.length),
            outputs: columns.slice(inputs.length),
            rules: rows.map((cells, row) => ({
              _id: `row${row + 1}`,
              ...Object.fromEntries(cells.map((cell, index) => [columns[index]?.id ?? '', cell])),
            })),
          },
        },
        { id: 'response', type: 'outputNode', name: 'Response' },
      ],
      edges: [
        { id: 'e1', sourceId: 'request', targetId: 'table', type: 'edge' },
        { id: 'e2', sourceId: 'table', targetId: 'response', type: 'edge' },
      ],
    },
  };
}

/** What a rule on a sales order can read and answer. */
export const ORDER_GUIDE = {
  reads: [
    {
      name: '',
      label: 'Sales order',
      record: 'SalesOrder',
      fields: [
        { name: 'number', label: 'Number', kind: 'text' },
        { name: 'total', label: 'Total', kind: 'number' },
        { name: 'priority', label: 'Priority', kind: 'text', options: ['normal', 'urgent'] },
      ],
    },
    {
      name: 'customer',
      label: 'Customer',
      record: 'Customer',
      fields: [{ name: 'tier', label: 'Tier', kind: 'text', options: ['standard', 'vip'] }],
    },
    {
      name: 'user',
      label: 'Who makes the change',
      fields: [{ name: 'role', label: 'Role', kind: 'text' }],
    },
  ],
  answers: [
    { name: 'allowed', label: 'Allow it', kind: 'yes_no' },
    { name: 'message', label: 'Message when it is refused', kind: 'text' },
    { name: 'require_role', label: 'Only with the role', kind: 'text' },
    { name: 'set.priority', label: 'Priority', kind: 'text', options: ['normal', 'urgent'] },
  ],
};

export const PLACES = {
  records: [
    {
      type: 'SalesOrder',
      title: 'Sales order',
      module: 'sales',
      moments: [
        {
          moment: 'create',
          key: 'record.salesorder.create',
          when: 'When a sales order is created',
        },
        {
          moment: 'update',
          key: 'record.salesorder.update',
          when: 'When a sales order is changed',
        },
      ],
    },
    {
      type: 'Customer',
      title: 'Customer',
      module: 'customers',
      moments: [
        { moment: 'create', key: 'record.customer.create', when: 'When a customer is created' },
      ],
    },
  ],
  actions: [
    {
      function: 'sellMembership',
      key: 'action.sellMembership',
      title: 'Sell membership',
      when: 'Before: sell membership',
      module: 'memberships',
    },
  ],
};

/** A rule as the list of all rules has it. */
export const entry = (key: string, title: string, over: Body = {}) => ({
  key,
  title,
  module: 'sales',
  source: 'platform_default',
  published: true,
  hasUnpublishedChanges: false,
  ...over,
});
