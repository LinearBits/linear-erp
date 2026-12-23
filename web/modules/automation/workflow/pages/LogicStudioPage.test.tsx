// @vitest-environment happy-dom
import type { ReactNode } from 'react';
import { act, cleanup, fireEvent, render, screen, within } from '@testing-library/react';
import { MemoryRouter, useNavigate } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { DEFAULT_ERP_PREFS, updateErpPrefs } from '@erp/hooks/useErpPrefs';
import { ErpApiError } from '@erp-platform/api/http';
import type { LogicRule } from '../lib/logicCatalog';
import type { DecisionTableRow } from '../lib/logicStudio';

const RULE: LogicRule = {
  key: 'pricing.volume_discount',
  title: 'Volume discount',
  description: '',
  module: 'pricing',
  kind: 'decision',
  representation: 'table',
  status: 'published',
  source: 'platform',
  published: true,
  hasUnpublishedChanges: false,
  tags: [],
  inputs: [],
  outputs: [],
  sample: {},
};

const OTHER_RULE: LogicRule = { ...RULE, key: 'pricing.bundle', title: 'Bundle price' };

const TABLE: DecisionTableRow = {
  id: 'dt_1',
  name: 'Tiers',
  content: { hit_policy: 'FIRST', inputs: ['quantity'], outputs: ['discount'], rules: [] },
  state: 'published',
  version: 3,
};

const SECOND: DecisionTableRow = { ...TABLE, id: 'dt_2', name: 'Bands' };

const mocks = vi.hoisted(() => ({
  catalog: null as readonly LogicRule[] | null,
  catalogError: null as string | null,
  reload: vi.fn(),
  tables: null as readonly unknown[] | null,
  deleteDecisionTable: vi.fn(),
  saveDecisionTable: vi.fn(),
  validateRule: vi.fn(),
  publishRule: vi.fn(),
  evaluateDecisionDraft: vi.fn(),
  evaluateDecisionTable: vi.fn(),
  toast: vi.fn(),
  denied: [] as readonly string[],
}));

vi.mock('@erp/hooks/useErpSession', () => ({
  useErpCan: () => (permission: string | undefined) => !mocks.denied.includes(permission ?? ''),
}));

vi.mock('@linearbits/sdk/ui', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@linearbits/sdk/ui')>()),
  useToast: () => ({ push: mocks.toast }),
}));

vi.mock('../lib/logicStudio', async (importOriginal) => ({
  ...(await importOriginal<typeof import('../lib/logicStudio')>()),
  deleteDecisionTable: mocks.deleteDecisionTable,
  saveDecisionTable: mocks.saveDecisionTable,
  validateRule: mocks.validateRule,
  publishRule: mocks.publishRule,
  evaluateDecisionDraft: mocks.evaluateDecisionDraft,
  evaluateDecisionTable: mocks.evaluateDecisionTable,
}));

vi.mock('@erp-platform/api/useErpResource', () => ({
  invalidateErpResources: vi.fn(),
  useErpResource: (key: string | null) => {
    const catalog = key === 'workflow:logic:catalog';
    const data =
      key === null
        ? undefined
        : catalog
          ? mocks.catalogError
            ? undefined
            : (mocks.catalog ?? [RULE, OTHER_RULE])
          : key.startsWith('workflow:logic:tables:')
            ? (mocks.tables ?? [TABLE])
            : key.startsWith('workflow:logic:detail:') || key === 'workflow:settings:info'
              ? {}
              : [];
    return {
      data,
      error: catalog ? mocks.catalogError : null,
      errorStatus: null,
      loading: false,
      reload: mocks.reload,
      updatedAt: null,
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

import LogicStudioPage from './LogicStudioPage';

function GoTo({ to }: { readonly to: string }) {
  const navigate = useNavigate();
  return (
    <button tabIndex={0} type="button" onClick={() => void navigate(to)}>
      Go elsewhere
    </button>
  );
}

function renderPage(at = '/erp/workflow/logic-studio', elsewhere = at) {
  const page = () => (
    <MemoryRouter initialEntries={[at]}>
      <LogicStudioPage />
      <GoTo to={elsewhere} />
    </MemoryRouter>
  );
  const view = render(page());
  return () => view.rerender(page());
}

const nameField = () => screen.getByRole('textbox', { name: /Table name/ }) as HTMLInputElement;

afterEach(() => {
  cleanup();
  mocks.catalog = null;
  mocks.catalogError = null;
  mocks.reload.mockClear();
  mocks.tables = null;
  mocks.deleteDecisionTable.mockReset();
  mocks.saveDecisionTable.mockReset();
  mocks.validateRule.mockReset();
  mocks.publishRule.mockReset();
  mocks.evaluateDecisionDraft.mockReset();
  mocks.evaluateDecisionTable.mockReset();
  mocks.toast.mockReset();
  mocks.denied = [];
  updateErpPrefs(() => DEFAULT_ERP_PREFS);
});

describe('LogicStudioPage', () => {
  it('keeps focus in the saved tables as they are deleted, then lands on New', async () => {
    mocks.tables = [TABLE, SECOND];
    mocks.deleteDecisionTable.mockResolvedValue(undefined);
    const rerender = renderPage();
    const deleteTable = async (name: string) => {
      const trash = screen.getByRole('button', { name: `Delete ${name}` });
      trash.focus();
      fireEvent.click(trash);
      const dialog = screen.getByRole('alertdialog', { name: `Delete ${name}?` });
      await act(async () => {
        fireEvent.click(within(dialog).getByRole('button', { name: 'Delete table' }));
      });
    };
    await deleteTable('Tiers');
    expect(mocks.deleteDecisionTable).toHaveBeenCalledWith('dt_1');
    mocks.tables = [SECOND];
    rerender();
    expect(document.activeElement).toBe(screen.getByRole('button', { name: /^Bands/ }));
    await deleteTable('Bands');
    mocks.tables = [];
    rerender();
    expect(document.activeElement).toBe(screen.getByRole('button', { name: 'New' }));
  });

  it('opens on the rule from the URL with its saved tables and a new table in the editor', () => {
    renderPage('/erp/workflow/logic-studio?rule=pricing.volume_discount');
    expect(
      (screen.getByRole('combobox', { name: 'Business rule' }) as HTMLSelectElement).value,
    ).toBe('pricing.volume_discount');
    expect(screen.getByRole('list', { name: 'Saved decision tables' }).textContent).toContain(
      'Tiers',
    );
    expect(nameField().value).toBe('');
    expect(nameField().getAttribute('aria-required')).toBe('true');
  });

  it('asks before an edited table is replaced by another one', () => {
    renderPage();
    fireEvent.change(nameField(), { target: { value: 'Volume tiers' } });
    fireEvent.click(screen.getByRole('button', { name: /Tiers/, pressed: false }));
    const dialog = screen.getByRole('alertdialog', { name: 'Discard changes?' });
    fireEvent.click(within(dialog).getByRole('button', { name: 'Cancel' }));
    expect(nameField().value).toBe('Volume tiers');

    fireEvent.click(screen.getByRole('button', { name: /Tiers/, pressed: false }));
    fireEvent.click(
      within(screen.getByRole('alertdialog', { name: 'Discard changes?' })).getByRole('button', {
        name: 'Discard changes',
      }),
    );
    expect(nameField().value).toBe('Tiers');
  });

  it('loads another table at once while nothing was changed', () => {
    renderPage();
    fireEvent.click(screen.getByRole('button', { name: /Tiers/, pressed: false }));
    expect(screen.queryByRole('alertdialog')).toBeNull();
    expect(nameField().value).toBe('Tiers');
  });

  it('asks before leaving JSON that does not parse yet, and not after it was dropped', () => {
    renderPage();
    fireEvent.click(screen.getByRole('button', { name: /Tiers/, pressed: false }));
    fireEvent.click(screen.getByRole('button', { name: 'JSON', pressed: false }));
    const json = () => screen.getByRole('textbox', { name: /Decision table JSON/ });
    fireEvent.change(json(), { target: { value: '{ "hit_policy": ' } });
    expect(json().getAttribute('aria-invalid')).toBe('true');

    const simulator = () => screen.getByRole('button', { name: /^Simulator/ });
    fireEvent.click(simulator());
    fireEvent.click(
      within(screen.getByRole('alertdialog', { name: 'Discard changes?' })).getByRole('button', {
        name: 'Cancel',
      }),
    );
    expect((json() as HTMLTextAreaElement).value).toBe('{ "hit_policy": ');

    fireEvent.click(simulator());
    fireEvent.click(
      within(screen.getByRole('alertdialog', { name: 'Discard changes?' })).getByRole('button', {
        name: 'Discard changes',
      }),
    );
    expect(screen.getByRole('textbox', { name: /Input JSON/ })).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: /^Decision tables/ }));
    fireEvent.click(screen.getByRole('button', { name: 'New' }));
    expect(screen.queryByRole('alertdialog')).toBeNull();
    expect(nameField().value).toBe('');
  });

  it('starts a new table when the rule in the URL changes', () => {
    renderPage(
      '/erp/workflow/logic-studio?rule=pricing.volume_discount',
      '/erp/workflow/logic-studio?rule=pricing.bundle',
    );
    fireEvent.click(screen.getByRole('button', { name: /Tiers/, pressed: false }));
    expect(nameField().value).toBe('Tiers');
    fireEvent.click(screen.getByRole('button', { name: 'Go elsewhere' }));
    expect(
      (screen.getByRole('combobox', { name: 'Business rule' }) as HTMLSelectElement).value,
    ).toBe('pricing.bundle');
    expect(nameField().value).toBe('');
    expect(screen.getByRole('button', { name: /Tiers/, pressed: false })).toBeTruthy();
  });

  it('keeps the rule on screen and its edited table when a refresh reorders the rules', () => {
    const rerender = renderPage();
    const rule = () => screen.getByRole('combobox', { name: 'Business rule' }) as HTMLSelectElement;
    expect(rule().value).toBe('pricing.volume_discount');
    fireEvent.change(nameField(), { target: { value: 'Volume tiers' } });
    mocks.catalog = [OTHER_RULE, RULE];
    rerender();
    expect(rule().value).toBe('pricing.volume_discount');
    expect(nameField().value).toBe('Volume tiers');
    expect(screen.queryByRole('alertdialog')).toBeNull();
  });

  it('keeps Validate focused and busy while the check runs, with Publish waiting', async () => {
    mocks.validateRule.mockReturnValue(new Promise(() => undefined));
    renderPage();
    const validate = screen.getByRole('button', { name: 'Validate' });
    validate.focus();
    await act(async () => {
      fireEvent.click(validate);
    });
    expect(mocks.validateRule).toHaveBeenCalledWith('pricing.volume_discount');
    expect(validate.hasAttribute('disabled')).toBe(false);
    expect(validate.getAttribute('aria-busy')).toBe('true');
    expect(document.activeElement).toBe(validate);
    expect(screen.getByRole('button', { name: 'Publish' }).hasAttribute('disabled')).toBe(true);
  });

  it('stores the grid as the decision document the rule engine runs', async () => {
    mocks.saveDecisionTable.mockResolvedValue({ id: 'dt_new', version: 1 });
    renderPage();
    fireEvent.change(nameField(), { target: { value: 'Volume tiers' } });
    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: 'Create table' }));
    });
    expect(mocks.saveDecisionTable).toHaveBeenCalledTimes(1);
    const [rule, id, name, content] = mocks.saveDecisionTable.mock.calls[0] as [
      string,
      string,
      string,
      { nodes: { type: string; content?: Record<string, unknown> }[]; edges: unknown[] },
    ];
    expect([rule, id, name]).toEqual(['pricing.volume_discount', '', 'Volume tiers']);
    expect(content.nodes.map((node) => node.type)).toEqual([
      'inputNode',
      'decisionTableNode',
      'outputNode',
    ]);
    expect(content.edges).toHaveLength(2);
    expect(content.nodes[1]?.content).toMatchObject({
      hitPolicy: 'first',
      inputs: [{ field: 'amount' }, { field: 'quantity' }],
      outputs: [{ field: 'discount_percent' }, { field: 'tier_label' }],
    });
    expect((content.nodes[1]?.content?.['rules'] as Record<string, string>[])[0]).toEqual({
      _id: 'r1',
      _description: 'Wholesale tier',
      in_1: '>= 1000',
      in_2: '>= 20',
      out_1: '15',
      out_2: '"Wholesale"',
    });
    expect(mocks.toast).toHaveBeenCalledWith('Decision table created', 'success');
    expect(screen.getByRole('button', { name: 'Update table' })).toBeTruthy();
  });

  it('updates a table on the version it opened, and says so when someone else saved first', async () => {
    mocks.saveDecisionTable.mockResolvedValueOnce({ id: 'dt_1', version: 4 });
    renderPage();
    fireEvent.click(screen.getByRole('button', { name: /Tiers/, pressed: false }));
    fireEvent.change(nameField(), { target: { value: 'Tiers 2' } });
    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: 'Update table' }));
    });
    expect(mocks.saveDecisionTable.mock.calls[0]?.slice(0, 3)).toEqual([
      'pricing.volume_discount',
      'dt_1',
      'Tiers 2',
    ]);
    expect(mocks.saveDecisionTable.mock.calls[0]?.[4]).toBe(3);

    mocks.saveDecisionTable.mockRejectedValueOnce(
      new ErpApiError('decision table was changed by another session', 409),
    );
    fireEvent.change(nameField(), { target: { value: 'Tiers 3' } });
    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: 'Update table' }));
    });
    expect(mocks.saveDecisionTable.mock.calls[1]?.[4]).toBe(4);
    expect(mocks.toast).toHaveBeenLastCalledWith(
      expect.stringContaining('Someone changed this table after you opened it.'),
      'error',
    );
    expect(nameField().value).toBe('Tiers 3');
  });

  it('says which cell cannot be stored instead of saving another table', async () => {
    renderPage();
    fireEvent.change(nameField(), { target: { value: 'Volume tiers' } });
    fireEvent.change(screen.getByRole('textbox', { name: 'Row 1 amount value' }), {
      target: { value: 'lots' },
    });
    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: 'Create table' }));
    });
    expect(mocks.saveDecisionTable).not.toHaveBeenCalled();
    expect(mocks.toast).toHaveBeenCalledWith(
      'Row 1, amount: ≥ compares numbers, and lots is not one.',
      'error',
    );
  });

  it('opens a stored table in the grid, and one the grid cannot hold as stored', () => {
    const column = (id: string, field: string) => ({ id, name: field, field, type: 'expression' });
    const tableOf = (fee: string, hitPolicy = 'first') => ({
      nodes: [
        { id: 'a', type: 'inputNode', name: 'Request' },
        {
          id: 'b',
          type: 'decisionTableNode',
          name: 'Fees',
          content: {
            hitPolicy,
            inputs: [column('i', 'amount')],
            outputs: [column('o', 'fee')],
            rules: [{ _id: 'x', i: '>= 100', o: fee }],
          },
        },
        { id: 'c', type: 'outputNode', name: 'Response' },
      ],
      edges: [
        { id: 'e1', sourceId: 'a', targetId: 'b', type: 'edge' },
        { id: 'e2', sourceId: 'b', targetId: 'c', type: 'edge' },
      ],
    });
    mocks.tables = [
      { ...TABLE, name: 'Flat fee', content: tableOf('5') },
      { ...SECOND, name: 'Share of the sale', content: tableOf('amount * 0.02', 'unique') },
    ];
    renderPage();
    fireEvent.click(screen.getByRole('button', { name: /^Flat fee/ }));
    expect(
      (screen.getByRole('textbox', { name: 'Row 1 amount value' }) as HTMLInputElement).value,
    ).toBe('100');
    expect(
      (screen.getByRole('textbox', { name: 'Row 1 output fee' }) as HTMLInputElement).value,
    ).toBe('5');

    fireEvent.click(screen.getByRole('button', { name: 'JSON', pressed: false }));
    const json = () => screen.getByRole('textbox', { name: /Decision table JSON/ });
    fireEvent.change(json(), {
      target: { value: JSON.stringify(tableOf('amount * 0.02', 'unique')) },
    });
    expect(json().getAttribute('aria-invalid')).toBe('true');
    expect(
      screen.getByText(/the grid cannot hold this document, its hit policy is "unique"/),
    ).toBeTruthy();
    // A formula is a cell of the grid, kept as stored.
    fireEvent.change(json(), { target: { value: JSON.stringify(tableOf('amount * 0.02')) } });
    fireEvent.click(screen.getByRole('button', { name: 'Visual grid', pressed: false }));
    expect(
      (screen.getByRole('textbox', { name: 'Row 1 output fee' }) as HTMLInputElement).value,
    ).toBe('=amount * 0.02');
    fireEvent.click(screen.getByRole('button', { name: 'New' }));
    fireEvent.click(
      within(screen.getByRole('alertdialog', { name: 'Discard changes?' })).getByRole('button', {
        name: 'Discard changes',
      }),
    );

    fireEvent.click(screen.getByRole('button', { name: /^Share of the sale/ }));
    expect(screen.queryByRole('alertdialog')).toBeNull();
    expect(screen.getByText('This table cannot be edited in the grid')).toBeTruthy();
    expect(screen.getByText(/its hit policy is "unique"/)).toBeTruthy();
    expect(screen.getByRole('region', { name: 'Stored decision table' }).textContent).toContain(
      '"o": "amount * 0.02"',
    );
    expect(screen.queryByRole('button', { name: 'Update table' })).toBeNull();
    expect(screen.queryByRole('textbox', { name: /Table name/ })).toBeNull();
    expect(screen.getByRole('button', { name: 'Evaluate on server' })).toBeTruthy();
    expect(mocks.saveDecisionTable).not.toHaveBeenCalled();
  });

  it('opens a stored tree in the tree editor, runs a scenario and shows the path taken', async () => {
    const tree: DecisionTableRow = {
      id: 'dt_tree',
      name: 'Discount by size',
      state: 'published',
      version: 2,
      content: {
        nodes: [
          {
            id: 'in',
            type: 'inputNode',
            name: 'Request',
            position: { x: 0, y: 0 },
          },
          {
            id: 'size',
            type: 'switchNode',
            name: 'Order size',
            position: { x: 300, y: 0 },
            content: {
              hitPolicy: 'first',
              statements: [
                { id: 'big', condition: 'amount >= 1000' },
                { id: 'rest', condition: '' },
              ],
            },
          },
          {
            id: 'big_table',
            type: 'decisionTableNode',
            name: 'Big orders',
            position: { x: 600, y: 0 },
            content: {
              hitPolicy: 'first',
              inputs: [{ id: 'c', field: 'tier', name: 'tier', type: 'expression' }],
              outputs: [
                {
                  id: 'o',
                  field: 'discount',
                  name: 'discount',
                  type: 'expression',
                },
              ],
              rules: [{ _id: 'gold', c: '"gold"', o: '10' }],
            },
          },
          {
            id: 'none',
            type: 'expressionNode',
            name: 'No discount',
            position: { x: 600, y: 200 },
            content: {
              expressions: [{ id: 'e', key: 'discount', value: '0' }],
            },
          },
          {
            id: 'out',
            type: 'outputNode',
            name: 'Response',
            position: { x: 900, y: 0 },
          },
        ],
        edges: [
          { id: 'e1', sourceId: 'in', targetId: 'size' },
          {
            id: 'e2',
            sourceId: 'size',
            targetId: 'big_table',
            sourceHandle: 'big',
          },
          {
            id: 'e3',
            sourceId: 'size',
            targetId: 'none',
            sourceHandle: 'rest',
          },
          { id: 'e4', sourceId: 'big_table', targetId: 'out' },
          { id: 'e5', sourceId: 'none', targetId: 'out' },
        ],
      },
    };
    mocks.tables = [tree];
    mocks.evaluateDecisionDraft.mockResolvedValue({
      result: { discount: 10 },
      duration: '90µs',
      trace: [
        { nodeId: 'in', name: 'Request', type: 'inputNode', order: 0 },
        {
          nodeId: 'size',
          name: 'Order size',
          type: 'switchNode',
          order: 1,
          branches: ['big'],
        },
        {
          nodeId: 'big_table',
          name: 'Big orders',
          type: 'decisionTableNode',
          order: 2,
          matchedRules: ['gold'],
          output: { discount: 10 },
        },
        { nodeId: 'out', name: 'Response', type: 'outputNode', order: 3 },
      ],
    });
    renderPage();
    fireEvent.click(screen.getByRole('button', { name: /^Discount by size/ }));
    expect(screen.getByText('Editing tree: Discount by size')).toBeTruthy();
    expect(screen.queryByText('This table cannot be edited in the grid')).toBeNull();
    expect(screen.getByRole('button', { name: 'Update tree' })).toBeTruthy();

    fireEvent.change(screen.getByRole('textbox', { name: /Scenario request/ }), {
      target: { value: '{"amount": 2400, "tier": "gold"}' },
    });
    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: 'Run scenario' }));
    });
    expect(mocks.evaluateDecisionDraft).toHaveBeenCalledTimes(1);
    const [ruleKey, content, input] = mocks.evaluateDecisionDraft.mock.calls[0] as [
      string,
      { nodes: { id: string }[] },
      unknown,
    ];
    expect(ruleKey).toBe('pricing.volume_discount');
    expect(content.nodes.map((n) => n.id)).toEqual(['in', 'size', 'big_table', 'none', 'out']);
    expect(input).toEqual({ amount: 2400, tier: 'gold' });
    const path = screen.getByRole('list', { name: 'Decision path' });
    expect(path.textContent).toContain('Took amount >= 1000');
    expect(path.textContent).toContain('Matched row 1');
    expect(path.textContent).not.toContain('No discount');
  });

  // Evaluating a drawn document is an editor's action; a reader decides the saved tree.
  it('runs a reader’s scenario on the saved tree, not on a drawn document', async () => {
    mocks.denied = ['workflowlogic:edit', 'workflowlogic:publish'];
    mocks.tables = [
      {
        ...TABLE,
        id: 'dt_tree',
        name: 'Flat discount',
        content: {
          nodes: [
            { id: 'in', type: 'inputNode', name: 'Request', position: { x: 0, y: 0 } },
            {
              id: 'flat',
              type: 'expressionNode',
              name: 'Flat',
              position: { x: 300, y: 0 },
              content: { expressions: [{ id: 'e', key: 'discount', value: '5' }] },
            },
            { id: 'out', type: 'outputNode', name: 'Response', position: { x: 600, y: 0 } },
          ],
          edges: [
            { id: 'e1', sourceId: 'in', targetId: 'flat' },
            { id: 'e2', sourceId: 'flat', targetId: 'out' },
          ],
        },
      },
    ];
    mocks.evaluateDecisionTable.mockResolvedValue({ result: { discount: 5 }, trace: [] });
    renderPage();
    fireEvent.click(screen.getByRole('button', { name: /^Flat discount/ }));
    expect(screen.getByText('Viewing tree: Flat discount')).toBeTruthy();
    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: 'Run scenario' }));
    });
    expect(mocks.evaluateDecisionDraft).not.toHaveBeenCalled();
    expect(mocks.evaluateDecisionTable).toHaveBeenCalledWith('dt_tree', expect.any(Object));
  });

  it('starts a new tree that cannot be saved while a branch leads nowhere', () => {
    mocks.tables = [];
    renderPage();
    fireEvent.click(screen.getByRole('button', { name: 'New tree' }));
    expect(screen.getByText('New decision tree')).toBeTruthy();
    expect(screen.getByText('Complete')).toBeTruthy();
    fireEvent.change(screen.getByRole('textbox', { name: /Tree name/ }), {
      target: { value: 'Order terms' },
    });
    expect(
      (screen.getByRole('button', { name: 'Create tree' }) as HTMLButtonElement).disabled,
    ).toBe(false);
    fireEvent.click(screen.getByRole('button', { name: /Switch/ }));
    expect(screen.getByRole('status', { name: 'Tree problems' }).textContent).toContain(
      'Switch, branch 2 is not linked to a step.',
    );
    expect(
      (screen.getByRole('button', { name: 'Create tree' }) as HTMLButtonElement).disabled,
    ).toBe(true);
  });

  it('shows a failed read of the rules with a retry', () => {
    mocks.catalogError = 'Offline';
    renderPage();
    const alert = screen.getByRole('alert');
    expect(alert.textContent).toContain('Could not load the business rules');
    fireEvent.click(within(alert).getByRole('button', { name: 'Try again' }));
    expect(mocks.reload).toHaveBeenCalled();
  });

  // With the approval gate on, a publish is a request: saying it went live was wrong.
  it('says a publish waits for approval when the gate holds it', async () => {
    mocks.publishRule.mockResolvedValue('pending');
    renderPage();
    fireEvent.click(screen.getByRole('button', { name: 'Publish' }));
    const dialog = screen.getByRole('dialog');
    fireEvent.change(within(dialog).getByRole('textbox', { name: /Change summary/ }), {
      target: { value: 'Holiday rules' },
    });
    await act(async () => {
      fireEvent.click(within(dialog).getByRole('button', { name: 'Publish rule' }));
    });
    expect(mocks.publishRule).toHaveBeenCalledWith('pricing.volume_discount', 'Holiday rules');
    expect(mocks.toast).toHaveBeenCalledWith(
      'Submitted for approval. The rule goes live once a reviewer approves it.',
      'success',
    );
  });

  it('shows validation diagnostics when publish fails with 422 details', async () => {
    mocks.publishRule.mockRejectedValue(
      new ErpApiError('Validation failed', 422, 'VALIDATION_ERROR', {
        valid: false,
        checks: [
          {
            id: 'lint',
            label: 'Table lint',
            status: 'fail',
            detail: 'Row 1 overlaps row 2',
            issues: [
              {
                code: 'OVERLAP',
                severity: 'error',
                table: 'Tiers',
                row: 1,
                message: 'Unreachable row after catch-all',
              },
            ],
          },
        ],
      }),
    );
    renderPage();
    fireEvent.click(screen.getByRole('button', { name: 'Publish' }));
    await act(async () => {
      fireEvent.click(
        within(screen.getByRole('dialog')).getByRole('button', { name: 'Publish rule' }),
      );
    });
    expect(screen.getByRole('status', { name: 'Validation diagnostics' }).textContent).toContain(
      'Unreachable row after catch-all',
    );
  });

  // The server refuses each of these to a reader; the page no longer offers them.
  it('offers a reader of the rules nothing the server would refuse', () => {
    mocks.denied = ['workflowlogic:edit', 'workflowlogic:publish', 'workflows:configure'];
    renderPage();
    expect(screen.queryByRole('button', { name: 'Publish' })).toBeNull();
    expect(screen.getByRole('button', { name: 'Validate' })).toBeTruthy();
    expect(screen.queryByRole('button', { name: 'New' })).toBeNull();
    expect(screen.queryByRole('button', { name: 'Delete Tiers' })).toBeNull();
    expect(screen.queryByRole('button', { name: 'Create table' })).toBeNull();
  });

  // Every publish refetches the catalog; what was typed into the simulator stays.
  it('keeps the simulator input when the catalog is read again', () => {
    mocks.catalog = [{ ...RULE, sample: { quantity: 3 } }, OTHER_RULE];
    const rerender = renderPage();
    fireEvent.click(screen.getByRole('button', { name: /^Simulator/ }));
    const input = () => screen.getByRole('textbox', { name: /Input JSON/ }) as HTMLTextAreaElement;
    expect(JSON.parse(input().value)).toEqual({ quantity: 3 });
    fireEvent.change(input(), { target: { value: '{ "quantity": 40 }' } });
    mocks.catalog = [{ ...RULE, sample: { quantity: 3 } }, OTHER_RULE];
    rerender();
    expect(input().value).toBe('{ "quantity": 40 }');
  });

  it('shows inline LintTable diagnostics after Validate', async () => {
    mocks.validateRule.mockResolvedValue({
      valid: false,
      checks: [
        {
          id: 'table_lint',
          label: 'Decision table lint',
          status: 'fail',
          detail: 'collect policy',
          issues: [
            {
              code: 'collect_hit_policy',
              severity: 'error',
              table: 'Tiers',
              row: 0,
              message: 'hit policy "collect" returns a list; use "first"',
            },
            {
              code: 'unreachable_row',
              severity: 'warning',
              table: 'Tiers',
              row: 2,
              message: 'can never match: row 1 already matches the same inputs',
            },
          ],
        },
      ],
      issues: [
        {
          code: 'collect_hit_policy',
          severity: 'error',
          table: 'Tiers',
          row: 0,
          message: 'hit policy "collect" returns a list; use "first"',
        },
        {
          code: 'unreachable_row',
          severity: 'warning',
          table: 'Tiers',
          row: 2,
          message: 'can never match: row 1 already matches the same inputs',
        },
      ],
    });
    renderPage();
    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: 'Validate' }));
    });
    const diag = screen.getByRole('status', { name: 'Validation diagnostics' });
    expect(diag.textContent).toContain('Publish blocked');
    expect(diag.textContent).toContain('hit policy "collect"');
    expect(diag.textContent).toContain('Row 2');
  });

  it('evaluates an unsaved decision table draft on the server before saving', async () => {
    mocks.evaluateDecisionDraft.mockResolvedValue({
      result: { discount: 15 },
      trace: [],
    });
    renderPage();
    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: 'Evaluate on server' }));
    });
    expect(mocks.evaluateDecisionDraft).toHaveBeenCalledWith(
      'pricing.volume_discount',
      expect.objectContaining({ nodes: expect.any(Array) }),
      expect.any(Object),
    );
    expect(screen.getByRole('region', { name: 'Scenario result' }).textContent).toContain('15');
  });

  it('creates a governed standalone custom table under custom.<slug>', async () => {
    mocks.saveDecisionTable.mockResolvedValue({ id: 'dt_custom_1', version: 1 });
    renderPage();
    fireEvent.click(screen.getByRole('button', { name: 'New custom table' }));
    const dialog = screen.getByRole('dialog', { name: 'New custom decision table' });
    fireEvent.change(within(dialog).getByRole('textbox', { name: /Table name/ }), {
      target: { value: 'Shipping Tier' },
    });
    expect(
      (within(dialog).getByRole('textbox', { name: /Table key/ }) as HTMLInputElement).value,
    ).toBe('shipping_tier');
    await act(async () => {
      fireEvent.click(within(dialog).getByRole('button', { name: 'Create custom table' }));
    });
    expect(mocks.saveDecisionTable).toHaveBeenCalledWith(
      'custom.shipping_tier',
      '',
      'Shipping Tier',
      expect.objectContaining({ nodes: expect.any(Array) }),
    );
    expect(screen.getByText('Editing: Shipping Tier')).toBeTruthy();
    expect(
      (screen.getByRole('combobox', { name: /Business rule/ }) as HTMLSelectElement).value,
    ).toBe('custom.shipping_tier');
  });

  it('keeps custom table inputs intact when creation fails and prefills untyped custom inputs in simulator', async () => {
    mocks.saveDecisionTable.mockRejectedValueOnce(new Error('Duplicate key'));
    mocks.catalog = [
      RULE,
      {
        ...RULE,
        key: 'custom.shipping_tier',
        title: 'Shipping Tier',
        module: 'custom',
        inputs: ['weight_kg', 'zone'],
        outputs: ['carrier'],
        sample: {},
      },
    ];
    renderPage();

    fireEvent.click(screen.getByRole('button', { name: 'New custom table' }));
    const dialog = screen.getByRole('dialog', { name: 'New custom decision table' });
    fireEvent.change(within(dialog).getByRole('textbox', { name: /Table name/ }), {
      target: { value: 'Shipping Tier' },
    });
    await act(async () => {
      fireEvent.click(within(dialog).getByRole('button', { name: 'Create custom table' }));
    });

    // Dialog remains open with typed fields preserved so the user can fix and retry.
    expect(
      (within(dialog).getByRole('textbox', { name: /Table name/ }) as HTMLInputElement).value,
    ).toBe('Shipping Tier');
    expect(
      (within(dialog).getByRole('textbox', { name: /Table key/ }) as HTMLInputElement).value,
    ).toBe('shipping_tier');

    fireEvent.click(within(dialog).getByRole('button', { name: 'Cancel' }));
    fireEvent.change(screen.getByRole('combobox', { name: 'Business rule' }), {
      target: { value: 'custom.shipping_tier' },
    });
    fireEvent.click(screen.getByRole('button', { name: /^Simulator/ }));
    const simInput = screen.getByRole('textbox', { name: /Input JSON/ }) as HTMLTextAreaElement;
    expect(JSON.parse(simInput.value)).toEqual({ weight_kg: '', zone: '' });
  });
});
