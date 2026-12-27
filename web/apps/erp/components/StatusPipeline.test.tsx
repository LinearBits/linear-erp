/**
 * @vitest-environment happy-dom
 */
import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import type { ErpEntitySurface } from '@erp/kit/entity';
import { buildEntityStatusPipeline, StatusPipeline } from './StatusPipeline';

afterEach(cleanup);

const SURFACE: ErpEntitySurface = {
  id: 'orders',
  entity: 'SalesOrder',
  title: 'Sales orders',
  noun: 'Sales order',
  resource: 'sales_orders',
  fields: [
    {
      key: 'status',
      label: 'Status',
      type: 'enum',
      options: [
        { value: 'draft', label: 'Draft' },
        { value: 'confirmed', label: 'Confirmed' },
        { value: 'fulfilled', label: 'Fulfilled' },
        { value: 'cancelled', label: 'Cancelled' },
      ],
    },
  ],
};

describe('StatusPipeline', () => {
  it('marks completed and current steps and triggers matching lifecycle actions', () => {
    const onStartAction = vi.fn();
    const confirmAction = {
      id: 'confirm_confirmed',
      label: 'Confirmed',
      done: 'Confirmed',
      from: ['draft'],
      run: vi.fn(),
    };
    const derived = buildEntityStatusPipeline({
      surface: SURFACE,
      record: { id: 'o1', status: 'draft' },
      eligibleActions: [confirmAction],
      busy: false,
      onStartAction,
    });
    expect(derived).not.toBeNull();
    // Side-branch terminal status 'cancelled' stays hidden while record is active.
    expect(derived!.steps.map((s) => s.key)).toEqual(['draft', 'confirmed', 'fulfilled']);

    render(<StatusPipeline steps={derived!.steps} currentStep={derived!.current} />);
    expect(screen.getByText('Draft').closest('[data-state]')?.getAttribute('data-state')).toBe(
      'current',
    );
    fireEvent.click(screen.getByRole('button', { name: 'Confirmed' }));
    expect(onStartAction).toHaveBeenCalledWith({ id: 'o1', status: 'draft' }, confirmAction);
  });

  it('never offers a destructive action as the way to a stage it only starts from', () => {
    const derived = buildEntityStatusPipeline({
      surface: SURFACE,
      record: { id: 'o1', status: 'fulfilled' },
      eligibleActions: [
        {
          id: 'cancel-confirmed',
          label: 'Cancel order',
          done: 'Cancelled',
          danger: true,
          run: vi.fn(),
        },
      ],
      busy: false,
      onStartAction: vi.fn(),
    });
    expect(derived!.steps.every((step) => step.onClick === undefined)).toBe(true);
  });
});
