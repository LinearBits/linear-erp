// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, expect, it, vi } from 'vitest';
import type { ApprovalNeed } from '../lib/approval';
import { LineSheet } from './DiscountSheet';

vi.mock('@erp/hooks/useErpSession', () => ({
  useErpRole: () => 'cashier',
  useErpCan: () => () => true,
}));
const policy = vi.hoisted(() => ({
  data: null as { requiresManagerPin: boolean; rule?: ApprovalNeed['rule'] } | null,
}));
vi.mock('@erp-platform/api/useErpResource', () => ({
  useErpResource: () => ({ data: policy.data, loading: false, error: null }),
  invalidateErpResources: vi.fn(),
}));
vi.mock('./ManagerApproval', () => ({
  ManagerApproval: ({
    need,
    onApproved,
  }: {
    need: ApprovalNeed;
    onApproved: (token: string) => void;
  }) => (
    <button tabIndex={0} type="button" onClick={() => onApproved('token')}>
      {`Manager: ${need.action} ${need.resourceId} ${need.amount} ${need.rule?.title ?? ''}`}
    </button>
  ),
}));

afterEach(cleanup);

function openLine(askRemoval: boolean) {
  const onRemove = vi.fn();
  render(
    <MemoryRouter>
      <LineSheet
        line={{ key: 'l-1', productId: 'p-1', name: 'Tea', quantity: 2, tax: null }}
        unitPrice={50}
        session={{ id: 'sess-1' }}
        currency="USD"
        decimals={2}
        pricesIncludeTax
        askRemoval={askRemoval}
        onApply={vi.fn()}
        onRemove={onRemove}
        onClose={vi.fn()}
      />
    </MemoryRouter>,
  );
  return onRemove;
}

it('takes a line off only once a manager approved it', () => {
  policy.data = {
    requiresManagerPin: true,
    rule: { key: 'pos.overring.policy', title: 'Voids and price changes' },
  };
  const onRemove = openLine(true);
  expect(onRemove).not.toHaveBeenCalled();
  fireEvent.click(
    screen.getByRole('button', {
      name: 'Manager: void_sale sess-1 100 Voids and price changes',
    }),
  );
  expect(onRemove).toHaveBeenCalledTimes(1);
});

it('takes a line off at once when the policy needs no manager', () => {
  policy.data = { requiresManagerPin: false };
  const onRemove = openLine(false);
  fireEvent.click(screen.getByRole('button', { name: 'Remove line' }));
  expect(onRemove).toHaveBeenCalledTimes(1);
});

it('says so before it takes a line off that the policy could not be asked about', () => {
  policy.data = null;
  const onRemove = openLine(false);
  fireEvent.click(screen.getByRole('button', { name: 'Remove line' }));
  expect(onRemove).not.toHaveBeenCalled();
  expect(screen.getByRole('alert').textContent).toContain(
    'Could not check whether removing Tea needs a manager.',
  );
  fireEvent.click(screen.getByRole('button', { name: 'Remove anyway' }));
  expect(onRemove).toHaveBeenCalledTimes(1);
});
