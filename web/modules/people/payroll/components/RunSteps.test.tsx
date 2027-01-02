// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen, within } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import type { ErpEntityAction } from '@erp/kit/entity';
import { RunSteps } from './RunSteps';

vi.mock('@erp/hooks/useErpActionContext', () => ({ useActionAvailable: () => () => true }));
vi.mock('@erp/hooks/useErpSession', () => ({ useErpCan: () => () => true }));
vi.mock('@linearbits/sdk/ui', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@linearbits/sdk/ui')>()),
  useToast: () => ({ push: vi.fn() }),
}));

afterEach(cleanup);

describe('RunSteps', () => {
  it('disables confirmation inputs while running and closes when eligibility disappears', async () => {
    let settle!: () => void;
    const actions: readonly ErpEntityAction[] = [
      {
        id: 'reverse',
        label: 'Reverse',
        from: ['approved'],
        done: 'Reversed',
        input: { key: 'booking_date', label: 'Booking date', type: 'date', required: true },
        reason: { label: 'Reason', required: true },
        run: () =>
          new Promise<void>((resolve) => {
            settle = resolve;
          }),
      },
    ];
    const view = render(
      <RunSteps
        record={{ id: 'r1', status: 'approved' }}
        actions={actions}
        resource="payroll_runs"
        onDone={vi.fn()}
        title="PR-001"
      />,
    );
    fireEvent.click(screen.getByRole('button', { name: 'Reverse' }));
    const dialog = screen.getByRole('dialog', { name: 'Reverse: PR-001' });
    const dateInput = within(dialog).getByLabelText(/^Booking date/) as HTMLInputElement;
    const reasonInput = within(dialog).getByLabelText(/^Reason/) as HTMLTextAreaElement;
    fireEvent.change(dateInput, { target: { value: '2026-06-30' } });
    fireEvent.change(reasonInput, { target: { value: 'Typo' } });
    fireEvent.click(within(dialog).getByRole('button', { name: 'Reverse' }));
    expect(dateInput.disabled).toBe(true);
    expect(reasonInput.disabled).toBe(true);
    settle();

    view.rerender(
      <RunSteps
        record={{ id: 'r1', status: 'cancelled' }}
        actions={actions}
        resource="payroll_runs"
        onDone={vi.fn()}
        title="PR-001"
      />,
    );
    expect(screen.queryByRole('dialog')).toBeNull();
  });
});
