// @vitest-environment happy-dom
import { act, cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';

const callErpFunction = vi.hoisted(() => vi.fn());
vi.mock('@erp-platform/api/client', () => ({ callErpFunction }));
vi.mock('@erp-platform/api/useErpResource', () => ({ invalidateErpResources: vi.fn() }));
vi.mock('@linearbits/sdk/ui', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@linearbits/sdk/ui')>()),
  useToast: () => ({ push: vi.fn() }),
}));

import { StandInSheet } from './StandInSheet';

afterEach(() => {
  cleanup();
  vi.clearAllMocks();
});

describe('StandInSheet', () => {
  it('locks row actions and header buttons while a stand-in mutation is in flight', async () => {
    let resolveCall!: () => void;
    callErpFunction.mockImplementationOnce(
      () =>
        new Promise<void>((resolve) => {
          resolveCall = resolve;
        }),
    );

    const onClose = vi.fn();
    render(
      <StandInSheet
        open
        onClose={onClose}
        userId="u1"
        stands={{
          data: {
            today: '2026-12-24',
            items: [
              {
                id: 's1',
                approver_id: 'u1',
                approver_name: 'Amal',
                stand_in_id: 'u2',
                stand_in_name: 'Omar',
                starts_on: '2026-12-24',
                ends_on: '2026-12-28',
                record_types: ['purchase_order'],
                state: 'active',
                can_edit: true,
                can_end: true,
              },
              {
                id: 's2',
                approver_id: 'u1',
                approver_name: 'Amal',
                stand_in_id: 'u3',
                stand_in_name: 'Noor',
                starts_on: '2026-12-29',
                ends_on: '2026-12-31',
                record_types: ['expense'],
                state: 'upcoming',
                can_edit: true,
                can_end: true,
              },
            ],
            people: [{ id: 'u1', name: 'Amal', can_name_for: true }],
            record_types: ['purchase_order', 'expense'],
          },
          error: null,
          loading: false,
          lastError: null,
          reload: vi.fn(),
        }}
      />,
    );

    fireEvent.click(screen.getAllByRole('button', { name: 'Hand back now' })[0]!);
    const closeBtns = screen.getAllByRole<HTMLButtonElement>('button', { name: /^Close$/ });
    expect(closeBtns.some((b) => b.disabled)).toBe(true);
    for (const btn of closeBtns) fireEvent.click(btn);
    expect(onClose).not.toHaveBeenCalled();
    expect(
      (screen.getByRole('button', { name: 'Name a stand-in' }) as HTMLButtonElement).disabled,
    ).toBe(true);
    for (const btn of screen.getAllByRole<HTMLButtonElement>('button', { name: 'Change' })) {
      expect(btn.disabled).toBe(true);
    }
    expect(
      screen.getAllByRole<HTMLButtonElement>('button', { name: 'Hand back now' })[1]!.disabled,
    ).toBe(true);

    await act(async () => resolveCall());
  });
});
