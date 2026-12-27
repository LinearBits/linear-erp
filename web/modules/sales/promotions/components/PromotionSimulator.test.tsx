// @vitest-environment happy-dom
import { act, cleanup, fireEvent, render, screen } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { PromotionSimulator } from './PromotionSimulator';

const callErpFunction = vi.hoisted(() => vi.fn());

vi.mock('@erp-platform/api/client', () => ({ callErpFunction }));
vi.mock('@erp/hooks/useRefLabels', () => ({
  useRefLabels: () => new Map([['promo-1', 'Winter sale']]),
}));
vi.mock('@erp/components/RefPicker', () => ({
  RefPicker: ({ entity, onChange }: { entity: string; onChange: (id: string) => void }) => (
    <button tabIndex={0} type="button" onClick={() => onChange('p1')}>
      Select {entity}
    </button>
  ),
}));

afterEach(() => {
  cleanup();
  callErpFunction.mockReset();
});

describe('PromotionSimulator', () => {
  it('requires a catalog product and a positive quantity even on form submission', () => {
    render(
      <MemoryRouter>
        <PromotionSimulator open onClose={() => undefined} currency="USD" />
      </MemoryRouter>,
    );
    const submit = screen.getByRole('button', { name: 'Evaluate cart' }) as HTMLButtonElement;
    const form = screen.getByRole('form', { name: 'Test cart' });
    expect(submit.disabled).toBe(true);
    expect(screen.queryByLabelText('Unit price')).toBeNull();
    fireEvent.submit(form);
    fireEvent.click(screen.getByText('Select Product'));
    expect(submit.disabled).toBe(false);
    for (const value of ['', '0', '-1', '1.5']) {
      fireEvent.change(screen.getByRole('spinbutton'), { target: { value } });
      expect(submit.disabled).toBe(true);
      fireEvent.submit(form);
    }
    expect(callErpFunction).not.toHaveBeenCalled();
  });

  it('drops the result once the cart it was evaluated on changes', async () => {
    callErpFunction.mockResolvedValue({ cart_total: 100, final_total: 90, total_discount: 10 });
    render(
      <MemoryRouter>
        <PromotionSimulator open onClose={() => undefined} currency="USD" />
      </MemoryRouter>,
    );
    fireEvent.click(screen.getByText('Select Product'));
    await act(async () => {
      fireEvent.submit(screen.getByRole('form', { name: 'Test cart' }));
    });
    expect(callErpFunction).toHaveBeenCalledOnce();
    expect(callErpFunction).toHaveBeenCalledWith('applyPromotions', {
      customer_id: undefined,
      channel: 'pos',
      items: [{ product_id: 'p1', quantity: 1 }],
      coupons: [],
    });
    expect(screen.getByText('Final: $90.00')).toBeTruthy();

    fireEvent.change(screen.getByRole('spinbutton'), { target: { value: '2' } });
    expect(screen.queryByText('Final: $90.00')).toBeNull();
  });

  it('names the promotions that did not apply', async () => {
    callErpFunction.mockResolvedValue({
      cart_total: 100,
      final_total: 100,
      rejected: { 'promo-1': 'promotion requires a customer for its per-customer limit' },
    });
    render(
      <MemoryRouter>
        <PromotionSimulator open onClose={() => undefined} currency="USD" />
      </MemoryRouter>,
    );
    fireEvent.click(screen.getByText('Select Product'));
    await act(async () => {
      fireEvent.submit(screen.getByRole('form', { name: 'Test cart' }));
    });
    expect(screen.getByText('Winter sale')).toBeTruthy();
  });

  it('shows what each applied promotion took off', async () => {
    callErpFunction.mockResolvedValue({
      cart_total: '100',
      final_total: '88',
      total_discount: '12',
      applied_promotions: [{ promotion_name: 'Winter sale', type: 'percentage', discount: '12' }],
    });
    render(
      <MemoryRouter>
        <PromotionSimulator open onClose={() => undefined} currency="USD" />
      </MemoryRouter>,
    );
    fireEvent.click(screen.getByText('Select Product'));
    await act(async () => {
      fireEvent.submit(screen.getByRole('form', { name: 'Test cart' }));
    });
    const applied = screen.getByRole('list', { name: 'Promotions applied' });
    expect(applied.textContent).toContain('Winter sale');
    expect(applied.textContent).toContain('−$12.00');
  });
});
