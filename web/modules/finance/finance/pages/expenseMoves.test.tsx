// @vitest-environment happy-dom
import type { ReactNode } from 'react';
import { act, cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { DEFAULT_ERP_PREFS, updateErpPrefs } from '@erp/hooks/useErpPrefs';
import { ErpApiError } from '@erp-platform/api/http';

const mocks = vi.hoisted(() => {
  const answers: Record<string, unknown> = {};
  const denied = new Set<string>();
  const call: { next: (...args: unknown[]) => Promise<unknown> } = { next: async () => ({}) };
  const toasts: unknown[][] = [];
  return { answers, denied, call, toasts };
});

vi.mock('@linearbits/sdk/ui', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@linearbits/sdk/ui')>()),
  useToast: () => ({ push: (...args: unknown[]) => mocks.toasts.push(args) }),
}));

vi.mock('@erp-platform/api/useErpResource', () => ({
  invalidateErpResources: () => undefined,
  useErpResource: (key: string | null) => ({
    data: key === null ? undefined : mocks.answers[key],
    error: null,
    errorStatus: null,
    loading: false,
    reload: () => undefined,
    updatedAt: null,
  }),
}));
vi.mock('@erp-platform/api/client', () => ({
  callErpFunction: (...args: unknown[]) => mocks.call.next(...args),
  listEntities: async () => ({ items: [], total: 0, hasMore: false }),
  getEntity: async () => ({}),
}));
vi.mock('@erp/hooks/useErpActionContext', () => ({
  useErpViewer: () => ({}),
  useActionAvailable: () => () => true,
}));
vi.mock('@erp/hooks/useErpSession', () => ({
  useErpCan: () => (permission: string) => !mocks.denied.has(permission),
  useErpCurrency: () => 'USD',
  useErpCompany: () => undefined,
  useErpBootstrap: () => ({ data: { enabledModules: new Set<string>() } }),
}));
vi.mock('@erp/components/ErpPage', () => ({
  ErpPage: ({
    actions,
    children,
  }: {
    readonly actions?: ReactNode;
    readonly children: ReactNode;
  }) => (
    <section>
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

import ExpenseBoardPage from './ExpenseBoardPage';

const page = (items: readonly Record<string, unknown>[]) => ({
  items,
  total: items.length,
  hasMore: false,
});

function renderBoard(status = 'pending', opened = '') {
  mocks.answers['entity:Expense:pending-approvals:expense:e1'] = new Map();
  mocks.answers['entity:Expense:finance-board'] = page([
    {
      id: 'e1',
      description: 'Courier',
      category: 'other',
      amount: 40,
      expense_date: '2026-11-20',
      status,
    },
  ]);
  mocks.answers['entity:CashierSession:open-petty'] = page([
    { id: 's1', session_number: 'S-001', register_id: 'r1' },
  ]);
  render(
    <MemoryRouter initialEntries={[`/?from=2026-11-01&to=2026-11-30${opened}`]}>
      <ExpenseBoardPage />
    </MemoryRouter>,
  );
}

const refusal = (reason: string, message: string) =>
  new ErpApiError(message, 403, undefined, {
    reason,
    approval_action: 'petty_cash',
    resource_id: 's1',
    amount: 12,
  });

function typePettyPayout() {
  fireEvent.click(screen.getByRole('button', { name: 'Direct paid / petty cash' }));
  fireEvent.change(screen.getByLabelText(/Open POS session/), { target: { value: 's1' } });
  fireEvent.change(screen.getByLabelText(/Amount/), { target: { value: '12' } });
  fireEvent.change(screen.getByLabelText(/Description/), { target: { value: 'Taxi' } });
}

type Sent = { readonly name: unknown; readonly payload: Record<string, unknown> };

const NEEDS_MANAGER = 'a manager must approve paying an expense from the drawer';
const payouts = (sent: readonly Sent[]) => sent.filter((c) => c.name === 'recordPettyCashExpense');

/**
 * Posts a payout the server wants approved and submits the manager's PIN. The
 * PIN check stays unanswered until the returned function lands it; `record`
 * answers the payouts after the first (refused) one.
 */
async function untilPinIsChecked(sent: Sent[], record: (nth: number) => unknown = () => ({})) {
  let answer: (res: unknown) => void = () => undefined;
  mocks.denied.add('expense:approve');
  mocks.call.next = async (name, payload) => {
    sent.push({ name, payload: payload as Record<string, unknown> });
    if (name === 'verifyEmployeePIN') return new Promise((resolve) => (answer = resolve));
    const nth = payouts(sent).length;
    if (nth === 1) throw refusal('approval_required', NEEDS_MANAGER);
    return record(nth);
  };
  renderBoard();
  typePettyPayout();
  fireEvent.click(screen.getByRole('button', { name: 'Post petty cash' }));
  const panel = await screen.findByRole('region', { name: 'Manager approval' });
  fireEvent.click(within(panel).getByText('Manager PIN'));
  fireEvent.change(within(panel).getByLabelText('Manager'), { target: { value: 'emp1' } });
  fireEvent.change(within(panel).getByLabelText('Their PIN'), { target: { value: '4321' } });
  fireEvent.click(within(panel).getByRole('button', { name: 'Approve' }));
  await waitFor(() => expect(sent.at(-1)?.name).toBe('verifyEmployeePIN'));
  return () =>
    act(async () => {
      answer({ success: true, data: { approval_token: 'tok' } });
      await new Promise((resolve) => setTimeout(resolve, 0));
    });
}

const postPayout = () =>
  act(async () => {
    fireEvent.click(screen.getByRole('button', { name: 'Post petty cash' }));
    await new Promise((resolve) => setTimeout(resolve, 0));
  });

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  for (const key of Object.keys(mocks.answers)) delete mocks.answers[key];
  mocks.denied.clear();
  mocks.toasts.length = 0;
  mocks.call.next = async () => ({});
  updateErpPrefs(() => DEFAULT_ERP_PREFS);
});

describe('Rejecting an expense', () => {
  it('blocks a rejection if the approval request changes after opening the sheet', () => {
    const sent = vi.fn(async () => ({}));
    mocks.call.next = sent;
    renderBoard();
    fireEvent.change(screen.getByLabelText('Move to another stage'), {
      target: { value: 'rejected' },
    });
    fireEvent.click(screen.getByRole('button', { name: 'Move' }));
    mocks.answers['entity:Expense:pending-approvals:expense:e1'] = new Map([
      ['e1', { approvalId: 'new-request', canDecide: true }],
    ]);
    fireEvent.change(screen.getByLabelText(/Why is it rejected\?/), {
      target: { value: 'No receipt' },
    });
    expect(screen.getByRole('button', { name: 'Reject' })).toHaveProperty('disabled', true);
    expect(screen.getByText(/This expense or its approval changed/)).toBeTruthy();
    expect(sent).not.toHaveBeenCalled();
  });

  it('keeps the sheet and the typed reason when the rejection fails, then closes once it lands', async () => {
    const sent: unknown[][] = [];
    mocks.call.next = async (...args) => {
      sent.push(args);
      if (sent.length === 1) throw new Error('Offline');
      return {};
    };
    renderBoard();
    fireEvent.change(screen.getByLabelText('Move to another stage'), {
      target: { value: 'rejected' },
    });
    fireEvent.click(screen.getByRole('button', { name: 'Move' }));
    const reason = screen.getByLabelText(/Why is it rejected\?/) as HTMLTextAreaElement;
    fireEvent.change(reason, { target: { value: 'No receipt' } });
    fireEvent.click(screen.getByRole('button', { name: 'Reject' }));

    const sheet = (await screen.findByText('Offline')).closest('[role="dialog"]');
    expect(sheet).not.toBeNull();
    expect(within(sheet as HTMLElement).getByText('Reject expense')).toBeTruthy();
    expect((screen.getByLabelText(/Why is it rejected\?/) as HTMLTextAreaElement).value).toBe(
      'No receipt',
    );

    fireEvent.click(screen.getByRole('button', { name: 'Reject' }));
    await waitFor(() => expect(screen.queryByText('Reject expense')).toBeNull());
    expect(sent.map(([name, payload]) => [name, payload])).toEqual([
      ['rejectExpense', { expense_id: 'e1', reason: 'No receipt' }],
      ['rejectExpense', { expense_id: 'e1', reason: 'No receipt' }],
    ]);
  });
});

describe('An expense that goes over a budget', () => {
  it('says so once it is submitted', async () => {
    const over = 'Budget "Couriers": committed 80.00 + this document 40.00 = 120.00';
    mocks.call.next = async () => ({ status: 'approved', budget_warnings: [over] });
    renderBoard('draft');
    fireEvent.change(screen.getByLabelText('Move to another stage'), {
      target: { value: 'pending' },
    });
    fireEvent.click(screen.getByRole('button', { name: 'Move' }));
    await waitFor(() =>
      expect(mocks.toasts.map(([message, tone]) => [message, tone])).toEqual([
        ['Expense submitted', 'success'],
        [over, 'warn'],
      ]),
    );
  });

  it('shows what the budget check said on the opened expense', () => {
    mocks.answers['entity:Expense:record:e1'] = {
      id: 'e1',
      status: 'pending',
      raw_payload: { budget_warnings: ['Budget "Couriers": 120.00 of 100.00'] },
    };
    renderBoard('pending', '&expense=e1');
    expect(screen.getByText('Budget "Couriers": 120.00 of 100.00')).toBeTruthy();
  });
});

describe('Petty cash by someone who may not approve expenses', () => {
  it('asks a manager for the approval the server wants and sends the payout again with it', async () => {
    mocks.denied.add('expense:approve');
    const sent: { readonly name: unknown; readonly payload: Record<string, unknown> }[] = [];
    mocks.call.next = async (name, payload) => {
      sent.push({ name, payload: payload as Record<string, unknown> });
      if (name === 'verifyEmployeePIN') return { success: true, data: { approval_token: 'tok' } };
      if (sent.filter((c) => c.name === 'recordPettyCashExpense').length === 1) {
        throw refusal(
          'approval_required',
          'a manager must approve paying an expense from the drawer',
        );
      }
      return {};
    };
    renderBoard();
    typePettyPayout();
    fireEvent.click(screen.getByRole('button', { name: 'Post petty cash' }));

    const panel = await screen.findByRole('region', { name: 'Manager approval' });
    fireEvent.click(within(panel).getByText('Manager PIN'));
    fireEvent.change(within(panel).getByLabelText('Manager'), { target: { value: 'emp1' } });
    fireEvent.change(within(panel).getByLabelText('Their PIN'), { target: { value: '4321' } });
    fireEvent.click(within(panel).getByRole('button', { name: 'Approve' }));

    await waitFor(() => expect(sent).toHaveLength(3));
    const [first, pin, retry] = sent;
    expect(first?.payload['approval_token']).toBeUndefined();
    expect(pin?.name).toBe('verifyEmployeePIN');
    expect(pin?.payload).toEqual({
      employee_id: 'emp1',
      pin: '4321',
      approver_role_filter: 'approver',
      register_id: 'r1',
      approval_action: 'petty_cash',
      approval_resource_id: 's1',
      approval_amount: 12,
    });
    expect(retry?.name).toBe('recordPettyCashExpense');
    expect(retry?.payload['approval_token']).toBe('tok');
    expect(retry?.payload['idempotency_key']).toBe(first?.payload['idempotency_key']);
    await waitFor(() =>
      expect(screen.queryByRole('region', { name: 'Manager approval' })).toBeNull(),
    );
  });

  it('drops the request for approval once the amount it was asked for changes', async () => {
    mocks.denied.add('expense:approve');
    mocks.call.next = async () => {
      throw refusal(
        'approval_required',
        'a manager must approve paying an expense from the drawer',
      );
    };
    renderBoard();
    typePettyPayout();
    fireEvent.click(screen.getByRole('button', { name: 'Post petty cash' }));
    expect(await screen.findByRole('region', { name: 'Manager approval' })).toBeTruthy();
    fireEvent.change(screen.getByLabelText(/Amount/), { target: { value: '15' } });
    expect(screen.queryByRole('region', { name: 'Manager approval' })).toBeNull();
  });

  it('does not offer the payout to a role that cannot ask for the approval, and says why', () => {
    mocks.denied.add('expense:approve');
    mocks.denied.add('pos:view');
    const sent: unknown[] = [];
    mocks.call.next = async (...args) => {
      sent.push(args);
      return {};
    };
    renderBoard();
    typePettyPayout();
    expect(screen.getByText(/A manager must approve the payout/)).toBeTruthy();
    const post = screen.getByRole('button', { name: 'Post petty cash' }) as HTMLButtonElement;
    expect(post.disabled).toBe(true);
    fireEvent.submit(document.querySelector('form') as HTMLFormElement);
    expect(sent).toEqual([]);
  });
});

describe('A manager approval that lands late, or before the payout can be posted', () => {
  it('does not book the payout when its amount changes while the PIN is checked', async () => {
    const sent: Sent[] = [];
    const land = await untilPinIsChecked(sent);
    fireEvent.change(screen.getByLabelText(/Amount/), { target: { value: '5' } });
    await land();
    expect(sent.map((c) => c.name)).toEqual(['recordPettyCashExpense', 'verifyEmployeePIN']);

    fireEvent.change(screen.getByLabelText(/Amount/), { target: { value: '12' } });
    expect(screen.getByRole('region', { name: 'Manager approval' })).toBeTruthy();
    await postPayout();
    expect(payouts(sent).at(-1)?.payload['approval_token']).toBeUndefined();
  });

  it('does not book the payout when the sheet is discarded while the PIN is checked', async () => {
    const sent: Sent[] = [];
    const land = await untilPinIsChecked(sent);
    fireEvent.click(screen.getByRole('button', { name: 'Cancel' }));
    fireEvent.click(screen.getByRole('button', { name: 'Discard changes' }));
    await land();
    expect(sent.map((c) => c.name)).toEqual(['recordPettyCashExpense', 'verifyEmployeePIN']);
  });

  it('keeps a collected approval through a post that stops and one that fails, until it books', async () => {
    const sent: Sent[] = [];
    const land = await untilPinIsChecked(sent, (nth) => {
      if (nth === 2) throw new Error('Offline');
      return {};
    });
    fireEvent.change(screen.getByLabelText(/Description/), { target: { value: '' } });
    await land();
    expect(screen.getByText('Enter an expense description.')).toBeTruthy();
    expect(screen.getByText(/A manager approved this payout/)).toBeTruthy();
    expect(screen.queryByRole('region', { name: 'Manager approval' })).toBeNull();
    expect(payouts(sent)).toHaveLength(1);

    fireEvent.change(screen.getByLabelText(/Description/), { target: { value: 'Taxi' } });
    await postPayout();
    expect(screen.getByText('Offline')).toBeTruthy();
    expect(screen.getByText(/A manager approved this payout/)).toBeTruthy();
    await postPayout();

    const [, failed, booked] = payouts(sent);
    expect(payouts(sent)).toHaveLength(3);
    expect(failed?.payload['approval_token']).toBe('tok');
    expect(booked?.payload['approval_token']).toBe('tok');
    expect(booked?.payload['idempotency_key']).toBe(failed?.payload['idempotency_key']);
    expect(screen.queryByText('Record petty cash payout')).toBeNull();
  });

  it('drops an approval the server refuses and asks for another', async () => {
    const sent: Sent[] = [];
    const land = await untilPinIsChecked(sent, (nth) => {
      throw nth === 2
        ? refusal('approval_refused', 'the approving user may not approve expenses')
        : refusal('approval_required', NEEDS_MANAGER);
    });
    await land();
    const panel = await screen.findByRole('region', { name: 'Manager approval' });
    expect(within(panel).getByText('the approving user may not approve expenses')).toBeTruthy();
    expect(screen.queryByText(/A manager approved this payout/)).toBeNull();
    await postPayout();
    expect(payouts(sent).map((c) => c.payload['approval_token'])).toEqual([
      undefined,
      'tok',
      undefined,
    ]);
  });

  it('asks for somebody else when the budget rule holds back what a manager approved', async () => {
    const held =
      'Budget "Utilities" exceeds the budget of 1000.00 by 100.00. Somebody who may approve budgets, such as a company administrator, has to do this';
    const sent: Sent[] = [];
    const land = await untilPinIsChecked(sent, (nth) => {
      throw nth === 2
        ? new ErpApiError(held, 422, undefined, {
            rule: 'budgeting.overage_policy',
            rule_title: 'Budget overage policy',
          })
        : refusal('approval_required', NEEDS_MANAGER);
    });
    await land();
    expect(screen.getByText(held)).toBeTruthy();
    expect(screen.queryByText(/A manager approved this payout/)).toBeNull();
    await postPayout();
    expect(await screen.findByRole('region', { name: 'Manager approval' })).toBeTruthy();
    expect(payouts(sent).map((c) => c.payload['approval_token'])).toEqual([
      undefined,
      'tok',
      undefined,
    ]);
  });

  it('drops a collected approval when the amount it was given for changes', async () => {
    const sent: Sent[] = [];
    const land = await untilPinIsChecked(sent);
    fireEvent.change(screen.getByLabelText(/Description/), { target: { value: '' } });
    await land();
    expect(screen.getByText(/A manager approved this payout/)).toBeTruthy();

    fireEvent.change(screen.getByLabelText(/Amount/), { target: { value: '5' } });
    expect(screen.queryByText(/A manager approved this payout/)).toBeNull();
    fireEvent.change(screen.getByLabelText(/Amount/), { target: { value: '12' } });
    expect(screen.getByRole('region', { name: 'Manager approval' })).toBeTruthy();
    fireEvent.change(screen.getByLabelText(/Description/), { target: { value: 'Taxi' } });
    await postPayout();
    expect(payouts(sent)).toHaveLength(2);
    expect(payouts(sent)[1]?.payload).toMatchObject({ amount: 12, session_id: 's1' });
    expect(payouts(sent)[1]?.payload['approval_token']).toBeUndefined();
  });
});

describe('Idempotency keys', () => {
  it('books under one key where the browser has no crypto.randomUUID', async () => {
    vi.stubGlobal('crypto', {});
    const sent: Sent[] = [];
    mocks.call.next = async (name, payload) => {
      sent.push({ name, payload: payload as Record<string, unknown> });
      throw new Error('Offline');
    };
    renderBoard();
    fireEvent.click(screen.getByRole('button', { name: 'Direct paid / petty cash' }));
    fireEvent.change(screen.getByLabelText(/Amount/), { target: { value: '12' } });
    fireEvent.change(screen.getByLabelText(/Description/), { target: { value: 'Taxi' } });
    fireEvent.click(screen.getByRole('button', { name: 'Post paid expense' }));
    expect(await screen.findByText('Offline')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Post paid expense' }));
    await waitFor(() => expect(sent).toHaveLength(2));
    const [first, retry] = sent.map((c) => c.payload['idempotency_key']);
    expect(first).toMatch(/^expense-\d+-[a-z0-9]+$/);
    expect(retry).toBe(first);
  });
});
