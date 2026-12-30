// @vitest-environment happy-dom
import type { ReactNode } from 'react';
import { cleanup, fireEvent, render, screen, within } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { LedgerFlag, LedgerReview } from '../lib/ledgerReview';

const flag = (patch: Partial<LedgerFlag>): LedgerFlag => ({
  journal_id: 'j-huge',
  number: 'JV-0042',
  description: 'Office refit',
  date: '2026-11-12',
  posted: '2026-11-12',
  posted_by: 'u1',
  manual: true,
  amount: 12400,
  severity: 'high',
  score: 4,
  reasons: [
    {
      kind: 'unusual_amount',
      severity: 'high',
      detail: '40 times what this account usually takes.',
      account_id: 'a-office',
      account_name: '6100 Office costs',
      amount: 12400,
      typical: 305,
    },
  ],
  ...patch,
});

const review: LedgerReview = {
  as_of: '2026-12-02',
  from: '2026-09-03',
  days: 90,
  summary: { journals: 420, manual: 36, flagged: 3, by_kind: { duplicate: 2, unusual_amount: 1 } },
  truncated: false,
  incomplete: false,
  benford: {
    lines: 900,
    deviation: 0.021,
    conformity: 'nonconforming',
    digits: [1, 2, 3, 4, 5, 6, 7, 8, 9].map((digit) => ({
      digit,
      count: digit === 4 ? 180 : 90,
      share: digit === 4 ? 20 : 10,
      expected: [30.1, 17.6, 12.5, 9.7, 7.9, 6.7, 5.8, 5.1, 4.6][digit - 1] ?? 0,
    })),
  },
  flags: [
    flag({}),
    flag({
      journal_id: 'j-first',
      number: 'JV-0050',
      description: '',
      amount: 295,
      reasons: [
        {
          kind: 'duplicate',
          severity: 'high',
          detail: 'Posts the same lines on the same day as JV-0051.',
          twin_id: 'j-second',
          amount: 295,
        },
      ],
    }),
    flag({
      journal_id: 'j-back',
      number: '',
      manual: false,
      amount: 305,
      severity: 'low',
      score: 1,
      reasons: [
        {
          kind: 'new_pairing',
          severity: 'low',
          detail: 'Debits and credits two accounts that have not been used together before.',
          account_id: 'a-rev',
          account_name: '4000 Sales',
          other_account_id: 'a-gone',
        },
      ],
    }),
  ],
};

const state = vi.hoisted(() => ({
  data: null as unknown,
  error: null as string | null,
  lastError: null as string | null,
  saveBlob: vi.fn<(file: Blob, name: string) => void>(),
  keys: [] as string[],
}));

vi.mock('@erp-platform/api/attachments', () => ({ saveBlob: state.saveBlob }));
vi.mock('@linearbits/sdk/ui', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@linearbits/sdk/ui')>()),
  useToast: () => ({ push: vi.fn() }),
}));
vi.mock('@erp-platform/api/useErpResource', () => ({
  invalidateErpResources: vi.fn(),
  useErpResource: (key: string) => {
    state.keys.push(key);
    return {
      data: state.data,
      loading: false,
      error: state.error,
      lastError: state.lastError,
      reload: vi.fn(),
    };
  },
}));
vi.mock('@erp-platform/api/client', () => ({ callErpFunction: vi.fn() }));
vi.mock('@erp/hooks/useErpSession', () => ({ useErpCurrency: () => 'USD' }));
vi.mock('@erp/components/ErpPage', () => ({
  ErpPage: ({
    title,
    children,
    actions,
  }: {
    readonly title: string;
    readonly children: ReactNode;
    readonly actions: ReactNode;
  }) => (
    <section aria-label={title}>
      {actions}
      {children}
    </section>
  ),
  ErpPanel: ({ title, children }: { readonly title?: string; readonly children: ReactNode }) => (
    <section aria-label={title}>{children}</section>
  ),
}));

import LedgerReviewPage from './LedgerReviewPage';

const show = () =>
  render(
    <MemoryRouter>
      <LedgerReviewPage />
    </MemoryRouter>,
  );

function showTable() {
  show();
  fireEvent.click(screen.getByRole('button', { name: 'Table' }));
}

beforeEach(() => {
  state.data = review;
  state.error = null;
  state.lastError = null;
  state.saveBlob.mockReset();
  state.keys = [];
});

afterEach(cleanup);

describe('LedgerReviewPage', () => {
  it('warns when the cached review fails to refresh', () => {
    state.lastError = 'offline';
    show();
    expect(screen.getByRole('alert').textContent).toContain('Could not refresh (offline)');
  });

  it('searches accounts across layouts and exports only the matching journals', async () => {
    show();
    fireEvent.change(screen.getByRole('searchbox', { name: 'Search journals' }), {
      target: { value: '4000 sales' },
    });
    expect(screen.getByRole('region', { name: 'Unnumbered journal' })).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Table' }));
    expect(screen.queryByText('JV-0042')).toBeNull();
    fireEvent.click(
      screen.getByRole('button', { name: /Download filtered ledger review as CSV/i }),
    );
    const csv = await state.saveBlob.mock.calls[0]![0].text();
    expect(csv).toContain('4000 Sales');
    expect(csv).not.toContain('JV-0042');
    expect(csv).not.toContain('JV-0050');
  });

  it('combines reasons and priority, showing an empty search instead of a clean review', () => {
    show();
    fireEvent.change(screen.getByRole('combobox', { name: 'Reason' }), {
      target: { value: 'duplicate' },
    });
    expect(screen.getByRole('region', { name: 'JV-0050' })).toBeTruthy();
    fireEvent.change(screen.getByRole('combobox', { name: 'Priority' }), {
      target: { value: 'low' },
    });
    expect(screen.getByText('No matching journals')).toBeTruthy();
    expect(screen.queryByText('Nothing stands out')).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: 'Clear filters' }));
    expect(screen.getByRole('region', { name: 'JV-0042' })).toBeTruthy();
  });

  it('reviews the selected journal inline and keeps the selection through layout switches', () => {
    show();
    const queue = screen.getByRole('list', { name: 'Flagged journals' });
    expect(
      within(screen.getByRole('region', { name: 'JV-0042' })).getByText('6100 Office costs'),
    ).toBeTruthy();
    const first = within(queue).getByRole('button', { name: /^JV-0042/ });
    first.focus();
    fireEvent.keyDown(first, { key: 'ArrowDown' });
    const next = within(queue).getByRole('button', { name: /^JV-0050/ });
    expect(next.getAttribute('aria-pressed')).toBe('true');
    expect(document.activeElement).toBe(next);
    expect(
      screen.getByRole('link', { name: 'Open the other journal' }).getAttribute('href'),
    ).toContain('id=j-second');
    fireEvent.click(screen.getByRole('button', { name: 'Table' }));
    expect(screen.queryByRole('list', { name: 'Flagged journals' })).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: 'Review' }));
    expect(screen.getByRole('region', { name: 'JV-0050' })).toBeTruthy();
  });

  it('sums up what was read and found', () => {
    show();
    const summary = within(screen.getByLabelText('Review summary'));
    expect(summary.getByText('To look at')).toBeTruthy();
    expect(summary.getByText('2 posted twice · 1 unusual amount')).toBeTruthy();
    expect(summary.getByText('420')).toBeTruthy();
    expect(summary.getByText('Entered by hand')).toBeTruthy();
    expect(summary.getByText('Unusual')).toBeTruthy();
  });

  it('lists the journals with why each is there', () => {
    showTable();
    const table = within(screen.getByLabelText('Journals to look at, the most pressing first'));
    expect(table.getByText('JV-0042')).toBeTruthy();
    expect(table.getByText('Unnumbered journal')).toBeTruthy();
    expect(table.getByText('Unusual amount')).toBeTruthy();
    expect(table.getByText('Posted twice')).toBeTruthy();
    expect(table.getByText('New pairing of accounts')).toBeTruthy();
    expect(table.getAllByText('Look first')).toHaveLength(2);
    expect(table.getByText('Minor')).toBeTruthy();
    expect(table.getByText('By the system')).toBeTruthy();
    expect(table.getByText('$12,400.00')).toBeTruthy();
  });

  it('opens a journal to its reasons, the account and the journal itself', () => {
    showTable();
    fireEvent.click(screen.getByText('JV-0042'));
    const why = within(screen.getByLabelText('Why it is listed'));
    expect(why.getByText(/40 times what this account usually takes\./)).toBeTruthy();
    expect(why.getByText(/\$12,400\.00 against a usual \$305\.00\./)).toBeTruthy();
    const account = why.getByText('6100 Office costs').closest('a')?.getAttribute('href') ?? '';
    expect(account).toContain('account-ledger');
    expect(account).toContain('account=a-office');
    expect(screen.getByText('Open the journal').closest('a')?.getAttribute('href')).toContain(
      'id=j-huge',
    );
  });

  it('links a duplicate to its twin and names a deleted account as such', () => {
    showTable();
    fireEvent.click(screen.getByText('JV-0050'));
    expect(screen.getByText('Open the other journal').closest('a')?.getAttribute('href')).toContain(
      'id=j-second',
    );
    cleanup();
    showTable();
    fireEvent.click(screen.getByText('Unnumbered journal'));
    expect(screen.getByText('An account that was deleted since')).toBeTruthy();
    expect(screen.getByText(/Written by the system on /)).toBeTruthy();
  });

  it('shows the first digits and which lead too often', () => {
    show();
    const digits = within(screen.getByLabelText('First digits against Benford’s law'));
    expect(digits.getByText('30.1%')).toBeTruthy();
    expect(digits.getByText('20.0%')).toBeTruthy();
    expect(
      screen.getByText(/Here 4, 9, 8, 7, 6 and 5 lead more often than expected\./),
    ).toBeTruthy();
  });

  it('does not repeat the sentence when an unusual amount has no usual one to show', () => {
    state.data = {
      ...review,
      flags: [
        flag({
          reasons: [
            {
              kind: 'unusual_amount',
              severity: 'medium',
              detail: 'Far above what this account usually takes.',
              account_id: 'a-office',
              account_name: '6100 Office costs',
              amount: 900,
            },
          ],
        }),
      ],
    };
    show();
    const why = screen.getByLabelText('Why it is listed').textContent ?? '';
    expect(why.split('Far above what this account usually takes.')).toHaveLength(2);
  });

  it('says so when a refresh fails and keeps the figures from before', () => {
    state.error = 'offline';
    show();
    expect(screen.getByRole('alert').textContent).toContain('Could not refresh (offline)');
    expect(screen.getByLabelText('Review summary')).toBeTruthy();
  });

  it('asks again when another window is chosen', () => {
    show();
    expect(state.keys.at(-1)).toBe('entity:JournalEntry:review:90');
    fireEvent.click(screen.getByText('12 months'));
    expect(state.keys.at(-1)).toBe('entity:JournalEntry:review:365');
  });

  it('says when nothing stands out, when the ledger was too large, and when it failed', () => {
    state.data = {
      ...review,
      flags: [],
      benford: null,
      summary: { journals: 12, manual: 1, flagged: 0, by_kind: {} },
    };
    const quiet = show();
    expect(screen.getAllByText('Nothing stands out')).toHaveLength(2);
    expect(screen.getByText('Too few amounts')).toBeTruthy();
    expect(screen.queryByLabelText('First digits against Benford’s law')).toBeNull();
    quiet.unmount();

    state.data = { ...review, incomplete: true, truncated: true };
    const large = show();
    expect(screen.getByText(/The ledger holds more than one review reads/)).toBeTruthy();
    expect(screen.getByText(/Showing the journals that most need a look\./)).toBeTruthy();
    large.unmount();

    state.data = null;
    state.error = 'offline';
    show();
    expect(screen.getByText('Could not review the ledger')).toBeTruthy();
    expect(screen.queryByLabelText('Review summary')).toBeNull();
  });
});
