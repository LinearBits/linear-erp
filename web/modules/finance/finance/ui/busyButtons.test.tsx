// @vitest-environment happy-dom
import type { ReactNode } from 'react';
import { cleanup, render, screen } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, describe, expect, it } from 'vitest';
import type { OpenItem } from '../lib/aging';
import type { BankStatementLine } from '../lib/bankStatement';
import type { ExpenseRow } from '../lib/expenses';
import type { FilingRow } from '../lib/taxFiling';
import { filingColumns } from './filingColumns';
import { openItemColumns } from './openItemsColumns';
import { StatementImportPreview } from './ReconciliationParts';
import { MatchCell } from './reconciliationColumns';
import { RejectExpenseSheet } from './RejectExpenseSheet';

const money = (value: number) => `$${value.toFixed(2)}`;

afterEach(cleanup);

function renderRow(cells: readonly ReactNode[]) {
  render(
    <MemoryRouter>
      {cells.map((cell, i) => (
        <div key={i}>{cell}</div>
      ))}
    </MemoryRouter>,
  );
}

/** A busy button keeps focus: it is marked busy and disabled for assistive tech, not natively disabled. */
function expectBusyAndFocusable(button: HTMLElement) {
  expect((button as HTMLButtonElement).disabled).toBe(false);
  expect(button.getAttribute('aria-busy')).toBe('true');
  expect(button.getAttribute('aria-disabled')).toBe('true');
  button.focus();
  expect(document.activeElement).toBe(button);
}

describe('busy finance buttons keep focus', () => {
  it('applying a payment keeps its own button focusable and holds the others', () => {
    const payment = (id: string): OpenItem => ({
      kind: 'payment',
      id,
      type: 'receipt',
      number: id.toUpperCase(),
      party_id: 'c1',
      party_name: 'Acme',
      date: '2026-11-01',
      due_date: '0001-01-01',
      amount: -50,
      currency: 'USD',
      foreign_amount: 0,
    });
    const columns = openItemColumns({
      side: 'receivable',
      party: 'Customer',
      asOf: '2026-11-30',
      money,
      canPay: true,
      canApply: true,
      applying: 'p1',
      onApply: () => undefined,
    });
    renderRow([payment('p1'), payment('p2')].flatMap((item) => columns.map((c) => c.render(item))));
    expectBusyAndFocusable(screen.getByRole('button', { name: 'Applying…' }));
    expect(
      (screen.getByRole('button', { name: 'Apply to open' }) as HTMLButtonElement).disabled,
    ).toBe(true);
  });

  it('filing a return keeps its own button focusable and holds the others', () => {
    const row = (id: string): FilingRow => ({
      key: id,
      label: `Q${id}`,
      start: '2026-07-01',
      end: '2026-09-30',
      closed: true,
      state: 'draft',
      taxReturn: { id, net_tax: 10 },
      days: 3,
    });
    const columns = filingColumns({
      money,
      canGenerate: false,
      canFile: true,
      busy: 'r1',
      generatePath: () => '/',
      onMove: () => undefined,
    });
    renderRow([row('r1'), row('r2')].flatMap((r) => columns.map((c) => c.render(r))));
    expectBusyAndFocusable(screen.getByRole('button', { name: 'Saving…' }));
    expect((screen.getByRole('button', { name: 'Mark filed' }) as HTMLButtonElement).disabled).toBe(
      true,
    );
  });

  it('unmatching a statement line keeps the button focusable while it saves', () => {
    const line: BankStatementLine = {
      id: 's1',
      account_id: 'b1',
      statement_date: '2026-11-03',
      description: 'Card',
      reference: '',
      amount: 40,
      ledger_id: 'l1',
    };
    renderRow([
      <MatchCell
        key="cell"
        line={line}
        candidates={[]}
        suggested={undefined}
        picked=""
        rule={undefined}
        pending
        signedOff={false}
        canWrite
        money={money}
        onPick={() => undefined}
        onMatch={() => undefined}
        onPostByRule={() => undefined}
        onMore={() => undefined}
        onUnmatch={() => undefined}
      />,
    ]);
    expectBusyAndFocusable(
      screen.getByRole('button', { name: 'Unmatch the statement line of $40.00' }),
    );
  });

  it('importing a statement keeps the import button focusable', () => {
    renderRow([
      <StatementImportPreview
        key="preview"
        preview={{
          fileName: 'nov.csv',
          lines: [{ date: '2026-11-03', description: 'Card', reference: '', amount: 40 }],
          skipped: 0,
        }}
        accountName="Main bank"
        importing
        money={money}
        onSwap={() => undefined}
        onCancel={() => undefined}
        onImport={() => undefined}
      />,
    ]);
    expectBusyAndFocusable(screen.getByRole('button', { name: 'Importing…' }));
  });

  it('rejecting an expense keeps the reject button focusable, and an empty reason still holds it', () => {
    const item: ExpenseRow = {
      id: 'e1',
      description: 'Courier',
      category: 'other',
      amount: 40,
      date: '2026-11-20',
      status: 'pending',
      rejectionReason: '',
    };
    const sheet = (reason: string, busy: boolean) => (
      <RejectExpenseSheet
        item={item}
        reason={reason}
        busy={busy}
        money={money}
        onReason={() => undefined}
        onReject={() => undefined}
        onClose={() => undefined}
      />
    );
    const { rerender } = render(sheet('Duplicate', true));
    expectBusyAndFocusable(screen.getByRole('button', { name: 'Rejecting…' }));
    rerender(sheet('', false));
    expect((screen.getByRole('button', { name: 'Reject' }) as HTMLButtonElement).disabled).toBe(
      true,
    );
  });
});
