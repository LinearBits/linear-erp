import { useState } from 'react';
import { fireEvent, render, screen, within } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { vi } from 'vitest';
import type { PlatformModule } from '@linearbits/sdk';
import { ErpRegistryContext } from '@erp/components/registryContext';
import type { AutomationCatalog, CatalogTrigger } from '../lib/automationCatalog';
import type { RecordField } from '../lib/recordFields';
import type { WorkflowNode, WorkflowNodeData } from '../lib/types';
import type { CalledWorkflow } from './CalledStart';
import { KindFields } from './StepFields';
import { StepScopeProvider } from './stepScope';

/**
 * Shows the settings of one step as the designer does, with the start and the
 * steps before it. Import it before anything else of the designer.
 */

interface Read {
  readonly data?: unknown;
  readonly error?: string;
  readonly status?: number;
}

const state = vi.hoisted(() => ({
  reads: {} as Record<string, Read>,
  denied: new Set<string>(),
  reload: vi.fn<(key: string | null) => void>(),
}));

/** Which reads were tried again. */
export const { reload } = state;

vi.mock('@erp-platform/api/useErpResource', () => ({
  invalidateErpResources: vi.fn(),
  useErpResource: (key: string | null) => {
    const types = key?.match(/^workflow:record-fields:by-type:(.*)$/)?.[1]?.split(',');
    const fieldsOf = (type: string) => state.reads[`workflow:record-fields:${type}`]?.data;
    const read: Read = types
      ? { data: Object.fromEntries(types.map((type) => [type, fieldsOf(type) ?? []])) }
      : ((key ? state.reads[key] : undefined) ?? {});
    return {
      data: read.data,
      error: read.error ?? null,
      errorStatus: read.status ?? null,
      loading: false,
      reload: () => state.reload(key),
      updatedAt: null,
    };
  },
}));
vi.mock('@erp/hooks/useErpSession', () => ({
  useErpCan: () => (permission: string) => !state.denied.has(permission),
}));
vi.mock('@erp/components/RefPicker', () => ({
  RefPicker: ({
    label,
    entity,
    value,
    onChange,
  }: {
    readonly label: string;
    readonly entity: string;
    readonly value: string;
    readonly onChange: (id: string) => void;
  }) => (
    <input
      aria-label={`${label}: ${entity}`}
      value={value}
      onChange={(event) => onChange(event.target.value)}
    />
  ),
}));

const MODULES = [
  { id: 'sales', title: 'Sales', backendModules: ['sales'] },
  { id: 'people', title: 'People', backendModules: ['hr'] },
  {
    id: 'finance',
    title: 'Accounting',
    backendModules: ['finance'],
    entities: [
      {
        entity: 'Invoice',
        fields: [
          { key: 'customer_id', label: 'Customer', required: true },
          { key: 'invoice_number', label: 'Number', required: true, form: false },
          { key: 'currency', label: 'Currency', required: true, defaultValue: 'EGP' },
          { key: 'due_date', label: 'Due date' },
        ],
      },
    ],
  },
] as unknown as readonly PlatformModule[];

const entity = (type: string, module: string, moduleEnabled = true) => ({
  type,
  module,
  moduleEnabled,
  readable: true,
  creatable: true,
  updatable: true,
  deletable: true,
});

export const appEvent = (
  eventName: string,
  module: string,
  moduleEnabled = true,
): CatalogTrigger => ({
  type: 'receive-erp-event',
  eventName,
  label: eventName,
  category: 'erp',
  module,
  moduleEnabled,
});

export const CATALOG: AutomationCatalog = {
  stepTypes: {},
  entities: [
    entity('SalesOrder', 'sales'),
    entity('Customer', 'sales'),
    entity('Invoice', 'finance'),
    entity('LeaveRequest', 'hr', false),
    {
      type: 'Invitation',
      module: 'invitations',
      moduleEnabled: true,
      readable: false,
      creatable: false,
      updatable: false,
      deletable: false,
      announced: true,
    },
  ],
  actions: [
    {
      entityType: 'SalesOrder',
      action: 'confirm',
      function: 'confirmSalesOrder',
      module: 'sales',
      moduleEnabled: true,
    },
    {
      entityType: 'Invoice',
      action: 'void',
      function: 'voidInvoice',
      reason: 'required',
      module: 'finance',
      moduleEnabled: true,
    },
  ],
  triggers: [appEvent('invoice.paid', 'finance'), appEvent('leave.approved', 'hr', false)],
  rules: [],
  decisionTables: [],
  edgeFunctions: [],
  modules: { sales: true, finance: true, hr: false },
  generatedAt: '',
};

export const ORDER_FIELDS: readonly RecordField[] = [
  { name: 'order_number', label: 'Order number', kind: 'text' },
  { name: 'status', label: 'Status', kind: 'text', options: ['draft', 'confirmed', 'on_hold'] },
  { name: 'total', label: 'Total', kind: 'number' },
  { name: 'deposit', label: 'Deposit', kind: 'number' },
  { name: 'due_date', label: 'Due date', kind: 'date' },
  { name: 'is_paid', label: 'Paid', kind: 'yes_no' },
  { name: 'customer_id', label: 'Customer', kind: 'record', record: 'Customer' },
  { name: 'custom_fields.region', label: 'Region', kind: 'text' },
];
export const CUSTOMER_FIELDS: readonly RecordField[] = [
  { name: 'name', label: 'Name', kind: 'text' },
  { name: 'credit_limit', label: 'Credit limit', kind: 'number' },
];

/** What the server answers, by the key each read is kept under. */
export function serve(reads: Readonly<Record<string, Read>> = {}): void {
  state.reads = {
    'workflow:automation-catalog': { data: CATALOG },
    'workflow:record-fields:SalesOrder': { data: ORDER_FIELDS },
    'workflow:record-fields:Customer': { data: CUSTOMER_FIELDS },
    ...reads,
  };
  state.denied.clear();
  state.reload.mockClear();
}

export function refuse(permission: string): void {
  state.denied.add(permission);
}

export const step = (
  id: string,
  type: WorkflowNode['type'],
  data: Partial<WorkflowNodeData>,
): WorkflowNode => ({ id, type, position: { x: 0, y: 0 }, data: { title: id, ...data } });

export const ORDER_CREATED = step('start', 'trigger', {
  event: 'entity.created',
  entityType: 'SalesOrder',
});

/** Opens the settings of `edited`, after the other steps in a row; what they hold now is `current()`. */
export function openStep(
  edited: WorkflowNode,
  {
    before = [ORDER_CREATED],
    startedFor = '',
    onLookUp,
    onReplace,
    called,
  }: {
    readonly before?: readonly WorkflowNode[];
    /** The kind of record a workflow started by hand is for. */
    readonly startedFor?: string;
    readonly onLookUp?: (() => void) | undefined;
    readonly onReplace?: (() => void) | undefined;
    readonly called?: CalledWorkflow;
  } = {},
) {
  let latest = { data: edited.data, startedFor };
  function Settings() {
    const [now, setNow] = useState(latest);
    latest = now;
    const node = { ...edited, data: now.data };
    const nodes = [...before, node];
    const edges = nodes.slice(1).map((target, index) => ({
      id: `to-${target.id}`,
      source: nodes[index]?.id ?? '',
      target: target.id,
    }));
    return (
      <StepScopeProvider
        nodeId={node.id}
        nodes={nodes}
        edges={edges}
        manualRecordType={now.startedFor}
      >
        <KindFields
          node={node}
          onChange={(patch) => setNow((was) => ({ ...was, data: { ...was.data, ...patch } }))}
          manualRecordType={now.startedFor}
          onManualRecordType={(type) => setNow((was) => ({ ...was, startedFor: type }))}
          onLookUp={onLookUp}
          onReplace={onReplace}
          called={called}
        />
      </StepScopeProvider>
    );
  }
  render(
    <ErpRegistryContext.Provider
      value={{ modules: MODULES, enabledModules: undefined, can: () => true }}
    >
      <MemoryRouter>
        <Settings />
      </MemoryRouter>
    </ErpRegistryContext.Provider>,
  );
  return { current: () => latest.data, startedFor: () => latest.startedFor };
}

const listOf = (picker: string) => within(screen.getByRole('listbox', { name: picker }));

/** Opens a picker and takes the choice of that name. */
export function choose(picker: string, name: string | RegExp): void {
  fireEvent.focus(screen.getByRole('combobox', { name: picker }));
  fireEvent.click(listOf(picker).getByRole('option', { name }));
}

/** The names a picker offers. */
export function offered(picker: string): readonly (string | null)[] {
  const input = screen.getByRole('combobox', { name: picker });
  fireEvent.focus(input);
  const names = listOf(picker)
    .getAllByRole('option')
    .map((option) => option.textContent);
  fireEvent.blur(input);
  return names;
}

/** The names a plain list offers. */
export const optionsOf = (label: string): readonly (string | null)[] =>
  [...screen.getByRole<HTMLSelectElement>('combobox', { name: label }).options].map(
    (option) => option.textContent,
  );

/** Fills in the field of that name; the star of a required one is not part of it. */
export function set(label: string, value: string): void {
  const named = (text: string) => text.replace(/\s*\*$/, '') === label;
  fireEvent.change(screen.getByLabelText(named), { target: { value } });
}
