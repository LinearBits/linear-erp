// @vitest-environment happy-dom
import type { ReactNode } from 'react';
import { act, cleanup, fireEvent, render, screen, within } from '@testing-library/react';
import { MemoryRouter, useLocation, useNavigate } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';

const WAITING = 'operations:inbox:waiting';
const MINE = 'operations:inbox:mine';
const DECIDED = 'operations:inbox:decided';
const failing = new Set<string>();
const lastErrors = new Map<string, string>();
const refused = new Set<string>();
let waitingItems: Record<string, unknown>[] = [];
const STAND_INS = 'operations:inbox:stand-ins';
const NO_STAND_INS = {
  today: '2026-12-24',
  items: [] as Record<string, unknown>[],
  people: [
    { id: 'me', name: 'Amal', can_name_for: true },
    { id: 'omar', name: 'Omar', can_name_for: false },
  ],
  record_types: ['purchase_order', 'expense'],
};
let standIns = NO_STAND_INS;
const RULE_CHANGES = 'workflow:logic:pending:senders';
let ruleChangeSenders: string[] = [];
const WORKFLOW_VERSIONS = 'workflow:documents:waiting:senders';
let workflowVersionSenders: string[] = [];
const request = (id: string, type: string, createdAt = '2026-12-01T09:00:00Z') => ({
  id,
  entity_type: type,
  entity_id: `rec-${id}`,
  status: 'pending',
  created_at: createdAt,
});
const reloads = new Map<string, ReturnType<typeof vi.fn>>();
const reloadOf = (key: string) => {
  const existing = reloads.get(key);
  if (existing) return existing;
  const fresh = vi.fn();
  reloads.set(key, fresh);
  return fresh;
};

vi.mock('@erp-platform/api/useErpResource', () => ({
  invalidateErpResources: vi.fn(),
  useErpResource: (key: string | null) => {
    const failed = key !== null && failing.has(key);
    const items = key === WAITING ? waitingItems : [];
    if (key === STAND_INS)
      return { data: standIns, error: null, loading: false, lastError: null, reload: vi.fn() };
    if (key === RULE_CHANGES || key === WORKFLOW_VERSIONS)
      return {
        data: failed
          ? undefined
          : key === RULE_CHANGES
            ? ruleChangeSenders
            : workflowVersionSenders,
        error: failed ? 'Offline' : null,
        loading: false,
        lastError: null,
        reload: reloadOf(key),
      };
    return {
      data:
        key && !failed
          ? key === MINE
            ? []
            : { items, total: items.length, truncated: false }
          : undefined,
      error: failed ? 'Offline' : null,
      errorStatus: null,
      lastErrorStatus: key && refused.has(key) ? 403 : null,
      loading: false,
      updatedAt: key && !failed ? Date.now() - 120_000 : null,
      lastError: key ? (lastErrors.get(key) ?? (failed ? 'Offline' : null)) : null,
      reload: key ? reloadOf(key) : vi.fn(),
    };
  },
}));
const decideCall = vi.fn((..._args: unknown[]) => Promise.resolve(null));
vi.mock('@erp-platform/api/client', () => ({
  listEntities: vi.fn(),
  callErpFunction: (...args: unknown[]) => decideCall(...args),
}));
const denied = new Set<string>();
vi.mock('@erp/hooks/useErpSession', () => ({
  useErpCan: () => (permission: string) => !denied.has(permission),
}));
vi.mock('@erp/hooks/useErpActionContext', () => ({
  useErpViewer: () => ({ userId: 'me' }),
  useActionAvailable: () => () => true,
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
      {actions}
      {children}
    </section>
  ),
}));

import { usePageShortcuts } from '@erp/components/pageKeys';
import ApprovalsInboxPage from './ApprovalsInboxPage';

function Where() {
  const location = useLocation();
  return <output data-testid="where">{`${location.pathname}${location.search}`}</output>;
}

function Back() {
  const navigate = useNavigate();
  return (
    <button tabIndex={0} type="button" onClick={() => void navigate(-1)}>
      Back
    </button>
  );
}

function PageKeys() {
  const keys = usePageShortcuts();
  return (
    <output data-testid="page-keys">{keys.map((k) => `${k.key}:${k.label}`).join('|')}</output>
  );
}

afterEach(() => {
  cleanup();
  vi.useRealTimers();
  failing.clear();
  lastErrors.clear();
  refused.clear();
  denied.clear();
  reloads.clear();
  waitingItems = [];
  standIns = NO_STAND_INS;
  ruleChangeSenders = [];
  workflowVersionSenders = [];
  decideCall.mockClear();
});

const inbox = (path: string) => (
  <MemoryRouter initialEntries={[path]}>
    <ApprovalsInboxPage />
    <Where />
    <Back />
    <PageKeys />
  </MemoryRouter>
);
const where = () => screen.getByTestId('where').textContent;

function renderInbox(path: string) {
  return render(inbox(path));
}

describe('ApprovalsInboxPage', () => {
  it('leads who may approve them to the changes of business rules that somebody else sent', () => {
    ruleChangeSenders = ['me', 'omar', 'lina'];
    renderInbox('/erp/operations/inbox');
    expect(screen.getByText('2 changes of business rules wait for approval')).toBeTruthy();
    expect(screen.getByRole('link', { name: 'See what waits' }).getAttribute('href')).toBe(
      '/erp/workflow/logic-changes',
    );
    cleanup();

    ruleChangeSenders = ['me'];
    renderInbox('/erp/operations/inbox');
    expect(screen.queryByText(/of business rules/)).toBeNull();
    cleanup();

    ruleChangeSenders = ['omar'];
    denied.add('workflowlogic:approve');
    denied.add('config_revision:approve');
    renderInbox('/erp/operations/inbox');
    expect(screen.queryByText(/of business rules/)).toBeNull();
  });

  it('counts the versions of workflows that somebody else sent as well', () => {
    workflowVersionSenders = ['me', 'omar'];
    renderInbox('/erp/operations/inbox');
    expect(screen.getByText('1 workflow version waits for approval')).toBeTruthy();
    expect(screen.getByText('What runs now keeps running until then.')).toBeTruthy();
    cleanup();

    ruleChangeSenders = ['omar'];
    renderInbox('/erp/operations/inbox');
    expect(
      screen.getByText('1 change of business rules and 1 workflow version wait for approval'),
    ).toBeTruthy();
    cleanup();

    // Whoever may not change workflows is refused the decision, so it is not asked for.
    denied.add('workflows:edit');
    renderInbox('/erp/operations/inbox');
    expect(screen.getByText('1 change of business rules waits for approval')).toBeTruthy();
  });

  it.each([
    [RULE_CHANGES, /the changes of business rules that wait/],
    [WORKFLOW_VERSIONS, /the workflow versions that wait/],
  ])('does not look as if nothing waited when %s could not be read', (key, words) => {
    failing.add(key);
    renderInbox('/erp/operations/inbox');
    const failure = screen.getByText(words);
    fireEvent.click(
      within(failure.closest('div') as HTMLElement).getByRole('button', { name: /again/i }),
    );
    expect(reloadOf(key)).toHaveBeenCalledOnce();
  });

  it('names a stand-in for the days away', async () => {
    renderInbox('/erp/operations/inbox');
    fireEvent.click(screen.getByRole('button', { name: 'Stand-ins' }));
    expect(where()).toContain('stand-in=');
    fireEvent.click(screen.getByRole('button', { name: 'Name a stand-in' }));
    expect(screen.queryByLabelText(/Who is away/)).toBeNull();
    const save = () => fireEvent.click(screen.getByRole('button', { name: 'Name the stand-in' }));
    save();
    expect(screen.getByText('Choose who stands in.')).toBeTruthy();
    fireEvent.change(screen.getByLabelText(/Who stands in/), { target: { value: 'omar' } });
    fireEvent.change(screen.getByLabelText(/Last day/), { target: { value: '2027-01-03' } });
    fireEvent.click(
      within(screen.getByRole('group', { name: 'Which requests the stand-in covers' })).getByRole(
        'button',
        { name: 'Purchase order' },
      ),
    );
    await act(async () => {
      save();
      await Promise.resolve();
    });
    expect(decideCall).toHaveBeenCalledWith('saveApprovalStandIn', {
      approver_id: 'me',
      stand_in_id: 'omar',
      starts_on: '2026-12-24',
      ends_on: '2027-01-03',
      record_types: ['purchase_order'],
    });
  });

  it('says for whom a request is decided, and hands a stand-in back', async () => {
    standIns = {
      ...NO_STAND_INS,
      items: [
        {
          id: 's1',
          approver_id: 'omar',
          approver_name: 'Omar',
          stand_in_id: 'me',
          stand_in_name: 'Amal',
          starts_on: '2026-12-20',
          ends_on: '2026-12-30',
          record_types: [],
          state: 'active',
          can_edit: false,
          can_end: true,
        },
      ],
    };
    waitingItems = [{ ...request('a', 'expense'), decides_for: 'omar' }];
    renderInbox('/erp/operations/inbox');
    expect(screen.getByText('You decide this for Omar.')).toBeTruthy();
    expect(screen.getByText(/^You decide for Omar until/)).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'See stand-ins' }));
    expect(screen.queryByRole('button', { name: 'Change' })).toBeNull();
    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: 'Hand back now' }));
      await Promise.resolve();
    });
    expect(decideCall).toHaveBeenCalledWith('endApprovalStandIn', { id: 's1' });
  });

  it('lets the only administrator decide their own request, and tells anybody else why not', () => {
    const own = { ...request('a', 'expense'), raw_payload: { requester_ids: ['me'] } };
    waitingItems = [own];
    const { unmount } = renderInbox('/erp/operations/inbox');
    expect(screen.queryByRole('button', { name: 'Approve' })).toBeNull();
    expect(screen.getByText(/somebody else has to decide/)).toBeTruthy();
    unmount();

    waitingItems = [{ ...own, can_self_approve: true }];
    renderInbox('/erp/operations/inbox');
    expect(screen.getByRole('button', { name: 'Approve' })).toBeTruthy();
    expect(screen.queryByText(/somebody else has to decide/)).toBeNull();
  });

  it('says which workflow asks and what for, and leads there only who may open it', () => {
    waitingItems = [
      {
        ...request('a', 'workflow_run'),
        raw_payload: { message: 'Order SO-7 is over 5,000. May we ship it?' },
        chain: {
          id: 'workflow:w-7',
          name: 'Check big orders',
          stages: [{ name: 'Manager', approver: { type: 'role', role: 'manager' } }],
        },
      },
    ];
    const { unmount } = renderInbox('/erp/operations/inbox');
    expect(screen.getByText('Order SO-7 is over 5,000. May we ship it?')).toBeTruthy();
    expect(screen.getByRole('link', { name: 'Check big orders' }).getAttribute('href')).toBe(
      '/erp/workflow/canvas/w-7',
    );
    unmount();

    denied.add('workflows:view');
    renderInbox('/erp/operations/inbox');
    expect(screen.getByText('Order SO-7 is over 5,000. May we ship it?')).toBeTruthy();
    expect(screen.queryByRole('link', { name: 'Check big orders' })).toBeNull();
  });

  it('shows a failed waiting read as the compact row in place of the figures', () => {
    failing.add(WAITING);
    renderInbox('/erp/operations/inbox?box=decided');
    const alerts = screen.getAllByRole('alert');
    expect(alerts).toHaveLength(1);
    expect(alerts[0]?.textContent).toContain('Could not load the waiting requests. Offline');
    fireEvent.click(screen.getByRole('button', { name: 'Try again' }));
    expect(reloads.get(WAITING)).toHaveBeenCalledTimes(1);
  });

  it('shows the list failure once as the card when the waiting box fails', () => {
    failing.add(WAITING);
    renderInbox('/erp/operations/inbox');
    const alerts = screen.getAllByRole('alert');
    expect(alerts).toHaveLength(1);
    expect(alerts[0]?.textContent).toContain('The requests could not load');
  });

  it('shows a viewer who may not read every request their own, whatever box the link names', () => {
    denied.add('approvalworkflow:view');
    renderInbox('/erp/operations/inbox?box=decided');
    expect(screen.queryByRole('status', { name: 'Loading requests' })).toBeNull();
    expect(screen.getByText('You have not asked for any approval')).toBeTruthy();
  });

  it('removes cached requests and decision shortcuts when a refresh is refused', () => {
    waitingItems = [request('a', 'expense')];
    const path = '/erp/operations/inbox';
    const view = render(inbox(path));
    expect(screen.getByRole('list', { name: 'Approval requests' })).toBeTruthy();
    lastErrors.set(WAITING, 'Access revoked');
    refused.add(WAITING);
    view.rerender(inbox(path));
    expect(screen.queryByRole('list', { name: 'Approval requests' })).toBeNull();
    expect(screen.queryByLabelText('Approvals at a glance')).toBeNull();
    fireEvent.keyDown(document.body, { key: 'a' });
    expect(decideCall).not.toHaveBeenCalled();
  });

  it('says when the requests were read', () => {
    renderInbox('/erp/operations/inbox');
    expect(screen.getByText(/^Updated/).textContent).toMatch(/2 min/);
  });

  it('combines text and stage filters while retaining the inbox totals', () => {
    waitingItems = [
      {
        ...request('a', 'expense'),
        raw_payload: { reference: 'PO-42', message: 'Annual renewal' },
      },
      { ...request('b', 'expense'), decides_for: 'omar', raw_payload: { reference: 'PO-13' } },
    ];
    renderInbox('/erp/operations/inbox');
    fireEvent.change(screen.getByLabelText('Search requests'), { target: { value: 'renewal 42' } });
    expect(screen.getByText('1 of 2 listed')).toBeTruthy();
    fireEvent.change(screen.getByLabelText('Request stage'), { target: { value: 'stand-in' } });
    expect(screen.getByText('No matching requests')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Clear filters' }));
    expect(screen.getByText('2 of 2 listed')).toBeTruthy();
    fireEvent.change(screen.getByLabelText('Request stage'), { target: { value: 'stand-in' } });
    expect(screen.getByText('1 of 2 listed')).toBeTruthy();
    expect(screen.getByText('You decide this for Omar.')).toBeTruthy();
  });

  it('orders dated stages ahead of undated requests and updates overdue status without a reload', () => {
    vi.useFakeTimers({ now: new Date('2026-12-01T09:00:00Z') });
    waitingItems = [
      request('a', 'expense'),
      {
        ...request('b', 'leave_request'),
        chain: {
          id: 'c1',
          stage_due_at: '2026-12-01T09:00:30Z',
          stages: [{ name: 'Manager' }],
        },
      },
    ];
    renderInbox('/erp/operations/inbox');
    fireEvent.change(screen.getByLabelText('Order requests'), { target: { value: 'deadline' } });
    const queue = screen.getByRole('list', { name: 'Approval requests' });
    expect(queue.firstElementChild?.textContent).toContain('Leave request');
    expect(within(queue).queryByText('Overdue')).toBeNull();
    act(() => vi.advanceTimersByTime(60_000));
    expect(within(queue).getByText('Overdue')).toBeTruthy();
  });

  it('offers to clear a kind filter that hides every request', () => {
    waitingItems = [request('a', 'expense'), request('b', 'leave_request')];
    renderInbox('/erp/operations/inbox?type=budget');
    expect(screen.getByText('No budget requests here')).toBeTruthy();
    expect(screen.getByText('Other kinds of request are listed.')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Clear filters' }));
    const cards = screen.getByRole('list', { name: 'Approval requests' });
    expect(cards.children).toHaveLength(2);
    expect(screen.queryByText('No budget requests here')).toBeNull();
  });

  it('says how long the oldest request has waited, with no weekly cutoff', () => {
    const daysAgo = (days: number) => new Date(Date.now() - days * 86_400_000).toISOString();
    waitingItems = [request('a', 'expense', daysAgo(2)), request('b', 'expense', daysAgo(12))];
    renderInbox('/erp/operations/inbox');
    const kpis = screen.getByLabelText('Approvals at a glance');
    const oldest = kpis.querySelector('time');
    expect(oldest?.textContent).toBe('12 days');
    expect(oldest?.getAttribute('dateTime')).toBe(waitingItems[1]?.['created_at']);
    expect(kpis.textContent).toContain('Asked ');
  });

  it('switches box in one history step and drops the kind filter', () => {
    waitingItems = [request('a', 'expense'), request('b', 'leave_request')];
    renderInbox('/erp/operations/inbox?type=expense');
    expect(screen.getByRole('list', { name: 'Approval requests' }).children).toHaveLength(1);
    fireEvent.click(screen.getByRole('button', { name: /Sent by me/ }));
    expect(where()).toBe('/erp/operations/inbox?box=mine');
    fireEvent.click(screen.getByRole('button', { name: 'Back' }));
    expect(where()).toBe('/erp/operations/inbox?type=expense');
  });

  it('lists its page keys for the shortcuts sheet', () => {
    waitingItems = [request('a', 'expense')];
    renderInbox('/erp/operations/inbox');
    expect(screen.getByTestId('page-keys').textContent).toBe(
      'j:Next request|k:Previous request|a:Approve the request|r:Reject the request|o:Open the record',
    );
  });

  it('reviews one request at a time and sends the selected id', async () => {
    waitingItems = [request('a', 'expense'), request('b', 'leave_request')];
    renderInbox('/erp/operations/inbox');
    const queue = screen.getByRole('list', { name: 'Approval requests' });
    const leave = within(queue).getByRole('button', { name: /Leave request/ });
    expect(screen.getAllByRole('button', { name: 'Approve' })).toHaveLength(1);
    fireEvent.click(leave);
    expect(leave.getAttribute('aria-pressed')).toBe('true');
    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: 'Approve' }));
    });
    expect(decideCall).toHaveBeenCalledWith('decideApprovalRequest', {
      approval_id: 'b',
      decision: 'approved',
    });
  });

  it('keeps a rejection draft attached to its own request during review', () => {
    waitingItems = [request('a', 'expense'), request('b', 'leave_request')];
    renderInbox('/erp/operations/inbox');
    const queue = screen.getByRole('list', { name: 'Approval requests' });
    fireEvent.click(screen.getByRole('button', { name: 'Reject' }));
    fireEvent.change(screen.getByRole('textbox', { name: 'Why is it rejected?' }), {
      target: { value: 'Missing receipt' },
    });
    fireEvent.click(within(queue).getByRole('button', { name: /Leave request/ }));
    expect(screen.queryByRole('textbox', { name: 'Why is it rejected?' })).toBeNull();
    fireEvent.click(within(queue).getByRole('button', { name: /Expense/ }));
    expect(screen.getByDisplayValue('Missing receipt')).toBeTruthy();
    expect(decideCall).not.toHaveBeenCalled();
  });

  it('does not expose decision actions or hotkeys to a viewer without approval rights', () => {
    waitingItems = [request('a', 'expense')];
    denied.add('approvalworkflow:approve');
    renderInbox('/erp/operations/inbox');
    expect(screen.getByRole('list', { name: 'Approval requests' })).toBeTruthy();
    expect(screen.queryByRole('button', { name: 'Approve' })).toBeNull();
    expect(screen.queryByRole('button', { name: 'Reject' })).toBeNull();
    fireEvent.keyDown(document.body, { key: 'a' });
    expect(decideCall).not.toHaveBeenCalled();
  });

  it('keeps focus on Approve while the decision is sent', async () => {
    waitingItems = [request('a', 'expense'), request('b', 'leave_request')];
    let settle: (value: null) => void = () => undefined;
    decideCall.mockImplementationOnce(
      () =>
        new Promise<null>((resolve) => {
          settle = resolve;
        }),
    );
    renderInbox('/erp/operations/inbox');
    fireEvent.click(screen.getByRole('button', { name: 'Detailed cards' }));
    const [approve, other] = screen.getAllByRole('button', { name: 'Approve' });
    if (!approve || !other) throw new Error('no approve buttons');
    approve.focus();
    fireEvent.click(approve);
    expect(approve.hasAttribute('disabled')).toBe(false);
    expect(approve.getAttribute('aria-disabled')).toBe('true');
    expect(document.activeElement).toBe(approve);
    expect(other.hasAttribute('disabled')).toBe(true);
    fireEvent.click(approve);
    expect(decideCall).toHaveBeenCalledTimes(1);
    await act(async () => {
      settle(null);
      await Promise.resolve();
    });
    expect(approve.getAttribute('aria-disabled')).toBeNull();
  });

  it('moves focus to the next request once an approved one leaves the list', async () => {
    waitingItems = [request('a', 'expense'), request('b', 'leave_request')];
    const { rerender } = renderInbox('/erp/operations/inbox');
    const approve = screen.getAllByRole('button', { name: 'Approve' })[0];
    if (!approve) throw new Error('no approve button');
    approve.focus();
    await act(async () => {
      fireEvent.click(approve);
      await Promise.resolve();
    });
    expect(decideCall).toHaveBeenCalledWith('decideApprovalRequest', {
      approval_id: 'a',
      decision: 'approved',
    });

    waitingItems = [request('b', 'leave_request')];
    rerender(inbox('/erp/operations/inbox'));
    const cards = screen.getByRole('list', { name: 'Approval requests' });
    expect(document.activeElement?.tagName).toBe('LI');
    expect(cards.contains(document.activeElement)).toBe(true);
    expect(document.activeElement?.textContent).toContain('Leave request');
    expect(document.activeElement?.hasAttribute('data-erp-landing')).toBe(true);
  });

  it('lands on the empty state’s action once the last waiting request is decided', async () => {
    waitingItems = [request('a', 'expense')];
    const { rerender } = renderInbox('/erp/operations/inbox');
    const approve = screen.getByRole('button', { name: 'Approve' });
    approve.focus();
    await act(async () => {
      fireEvent.click(approve);
      await Promise.resolve();
    });

    waitingItems = [];
    rerender(inbox('/erp/operations/inbox'));
    expect(screen.getByText('Nothing is waiting for a decision')).toBeTruthy();
    expect(document.activeElement).toBe(
      screen.getByRole('button', { name: 'See decided requests' }),
    );
  });

  it('keeps focus on Reject while the reason is sent, even once the reason is cleared', async () => {
    waitingItems = [request('a', 'expense')];
    let settle: (value: null) => void = () => undefined;
    decideCall.mockImplementationOnce(
      () =>
        new Promise<null>((resolve) => {
          settle = resolve;
        }),
    );
    renderInbox('/erp/operations/inbox');
    fireEvent.click(screen.getByRole('button', { name: 'Reject' }));
    const reason = screen.getByRole('textbox', { name: 'Why is it rejected?' });
    fireEvent.change(reason, { target: { value: 'Over budget' } });
    const reject = screen.getByRole('button', { name: 'Reject' });
    reject.focus();
    fireEvent.submit(reject.closest('form') as HTMLFormElement);
    expect(decideCall).toHaveBeenCalledWith('decideApprovalRequest', {
      approval_id: 'a',
      decision: 'rejected',
      reason: 'Over budget',
    });

    fireEvent.change(reason, { target: { value: '' } });
    expect(reject.hasAttribute('disabled')).toBe(false);
    expect(reject.getAttribute('aria-disabled')).toBe('true');
    expect(document.activeElement).toBe(reject);
    await act(async () => {
      settle(null);
      await Promise.resolve();
    });
  });

  it('refreshes the waiting figures with the open box', () => {
    renderInbox('/erp/operations/inbox?box=decided');
    fireEvent.click(screen.getByRole('button', { name: 'Refresh' }));
    expect(reloads.get(DECIDED)).toHaveBeenCalledTimes(1);
    expect(reloads.get(WAITING)).toHaveBeenCalledTimes(1);
  });

  it('refreshes only the waiting read in the waiting box', () => {
    renderInbox('/erp/operations/inbox');
    fireEvent.click(screen.getByRole('button', { name: 'Refresh' }));
    expect(reloads.get(WAITING)).toHaveBeenCalledTimes(1);
    expect(reloads.get(DECIDED)).toBeUndefined();
  });

  it('says quietly when a refresh failed over the requests still shown', () => {
    waitingItems = [request('a', 'expense')];
    lastErrors.set(WAITING, 'Offline');
    renderInbox('/erp/operations/inbox');
    expect(screen.queryByRole('alert')).toBeNull();
    const line = screen
      .getByText('Could not load the requests. Offline')
      .closest<HTMLElement>('[role="status"]');
    expect(line?.getAttribute('aria-live')).toBe('off');
    expect(screen.getByRole('list', { name: 'Approval requests' }).children).toHaveLength(1);
    expect(screen.queryByRole('button', { name: 'Approve' })).toBeNull();
    fireEvent.keyDown(document.body, { key: 'a' });
    expect(decideCall).not.toHaveBeenCalled();
    if (!line) throw new Error('no quiet failure line');
    fireEvent.click(within(line).getByRole('button', { name: 'Try again' }));
    expect(reloads.get(WAITING)).toHaveBeenCalledTimes(1);
  });

  it('keeps focus in the list once a retried refresh succeeds', () => {
    waitingItems = [request('a', 'expense'), request('b', 'leave_request')];
    lastErrors.set(WAITING, 'Offline');
    const { rerender } = renderInbox('/erp/operations/inbox');
    const line = screen
      .getByText('Could not load the requests. Offline')
      .closest<HTMLElement>('[role="status"]');
    if (!line) throw new Error('no quiet failure line');
    const retry = within(line).getByRole('button', { name: 'Try again' });
    retry.focus();
    fireEvent.click(retry);
    expect(reloads.get(WAITING)).toHaveBeenCalledTimes(1);

    lastErrors.delete(WAITING);
    rerender(inbox('/erp/operations/inbox'));
    expect(line.isConnected).toBe(false);
    expect(document.activeElement?.tagName).toBe('LI');
    expect(document.activeElement?.getAttribute('aria-current')).toBe('true');
    expect(document.activeElement?.hasAttribute('data-erp-landing')).toBe(true);
  });

  it('moves focus to the waiting figures once they refresh again from another box', () => {
    waitingItems = [request('a', 'expense')];
    lastErrors.set(WAITING, 'Offline');
    const { rerender } = renderInbox('/erp/operations/inbox?box=decided');
    const line = screen
      .getByText('Could not load the waiting requests. Offline')
      .closest<HTMLElement>('[role="status"]');
    if (!line) throw new Error('no quiet failure line');
    within(line).getByRole('button', { name: 'Try again' }).focus();

    lastErrors.delete(WAITING);
    rerender(inbox('/erp/operations/inbox?box=decided'));
    expect(line.isConnected).toBe(false);
    expect(document.activeElement).toBe(screen.getByLabelText('Approvals at a glance'));
  });

  it('says quietly when the waiting figures failed to refresh in another box', () => {
    waitingItems = [request('a', 'expense')];
    lastErrors.set(WAITING, 'Offline');
    renderInbox('/erp/operations/inbox?box=decided');
    expect(screen.queryByRole('alert')).toBeNull();
    expect(screen.getByLabelText('Approvals at a glance')).toBeTruthy();
    expect(
      screen.getByText('Could not load the waiting requests. Offline').closest('[role="status"]'),
    ).toBeTruthy();
    expect(screen.queryByText('Could not load the requests. Offline')).toBeNull();
  });
});
