// @vitest-environment happy-dom
import type { ComponentProps } from 'react';
import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import type { QueuedSheet } from '../lib/approvals';
import { ApprovalDecisionSheet } from './ApprovalDecisionSheet';

const sheet = (id: string, employeeId: string): QueuedSheet => ({
  id,
  name: `Week ${id}`,
  employeeId,
  start: '2026-11-30',
  end: '2026-12-06',
  submittedAt: '2026-12-01T09:00:00Z',
});

const NAMES: Readonly<Record<string, string>> = { e1: 'Ana', e2: 'Bo' };

function renderSheet(props: Partial<ComponentProps<typeof ApprovalDecisionSheet>>) {
  const onConfirm = vi.fn();
  const view = render(
    <ApprovalDecisionSheet
      pending={null}
      reason=""
      onReasonChange={() => {}}
      busy={false}
      error={null}
      hours={null}
      nameOf={(id) => NAMES[id] ?? 'Employee'}
      onCancel={() => {}}
      onConfirm={onConfirm}
      {...props}
    />,
  );
  return { ...view, onConfirm };
}

afterEach(cleanup);

describe('ApprovalDecisionSheet', () => {
  it('names the send-back reason without an asterisk and requires it', () => {
    const pending = { kind: 'reject', sheet: sheet('t1', 'e1') } as const;
    const { rerender, onConfirm } = renderSheet({ pending });

    const reason = screen.getByRole('textbox', { name: 'Reason (the employee sees this)' });
    expect(reason.getAttribute('aria-required')).toBe('true');
    const sendBack = screen.getByRole('button', { name: 'Send back' });
    expect((sendBack as HTMLButtonElement).disabled).toBe(true);

    rerender(
      <ApprovalDecisionSheet
        pending={pending}
        reason="Friday is missing"
        onReasonChange={() => {}}
        busy={false}
        error={null}
        hours={null}
        nameOf={(id) => NAMES[id] ?? 'Employee'}
        onCancel={() => {}}
        onConfirm={onConfirm}
      />,
    );
    fireEvent.click(screen.getByRole('button', { name: 'Send back' }));
    expect(onConfirm).toHaveBeenCalledTimes(1);
  });

  it('words a batch with count-aware nouns, and leaves the total out while hours are unknown', () => {
    const { unmount } = renderSheet({
      pending: { kind: 'bulk', sheets: [sheet('t1', 'e1')] },
      hours: new Map([['t1', 1]]),
    });
    expect(screen.getByText(/^Approves 1 timesheet totalling 1 hour\./)).toBeTruthy();
    unmount();

    renderSheet({ pending: { kind: 'bulk', sheets: [sheet('t1', 'e1'), sheet('t2', 'e2')] } });
    expect(screen.getByText(/^Approves 2 timesheets\. Hourly staff/)).toBeTruthy();
    expect(screen.getByRole('list', { name: 'Timesheets to approve' }).textContent).toContain('Bo');
  });
});
