// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, expect, it, vi } from 'vitest';
import type { ApprovalNeed } from '../lib/approval';
import { LineSheet } from './DiscountSheet';

vi.mock('@erp/hooks/useErpSession', () => ({ useErpRole: () => 'cashier' }));
vi.mock('@erp-platform/api/useErpResource', () => ({
  useErpResource: () => ({ data: { requiresManagerPin: true }, loading: false, error: null }),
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
      {`Manager: ${need.action} ${need.resourceId} ${need.amount}`}
    </button>
  ),
}));

afterEach(cleanup);

it('takes a line off only once a manager approved it', () => {
  const onRemove = vi.fn();
  render(
    <LineSheet
      line={{ key: 'l-1', productId: 'p-1', name: 'Tea', quantity: 2, tax: null }}
      unitPrice={50}
      session={{ id: 'sess-1' }}
      currency="USD"
      decimals={2}
      pricesIncludeTax
      askRemoval
      onApply={vi.fn()}
      onRemove={onRemove}
      onClose={vi.fn()}
    />,
  );
  expect(onRemove).not.toHaveBeenCalled();
  fireEvent.click(screen.getByRole('button', { name: 'Manager: void_sale sess-1 100' }));
  expect(onRemove).toHaveBeenCalledTimes(1);
});
