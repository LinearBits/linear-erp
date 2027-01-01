// @vitest-environment happy-dom
import { act, cleanup, fireEvent, render, screen, within } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { PromotionSimulator } from './PromotionSimulator';

const callErpFunction = vi.hoisted(() => vi.fn());

vi.mock('@erp-platform/api/client', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@erp-platform/api/client')>()),
  callErpFunction,
}));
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
  it('evaluates separate cart lines and multiple coupon codes, and explains policy exclusions', async () => {
    callErpFunction.mockResolvedValue({
      cart_total: 300,
      final_total: 270,
      total_discount: 30,
      applied_promotions: [
        {
          promotion_name: 'Winter sale',
          discount: 30,
          lines: [
            { index: 0, discount: 10 },
            { index: 1, discount: 20 },
          ],
        },
      ],
      left_out: [{ promotion_id: 'x', promotion_name: 'Summer', reason: 'Cannot stack' }],
    });
    render(
      <MemoryRouter>
        <PromotionSimulator open onClose={() => undefined} currency="USD" />
      </MemoryRouter>,
    );
    fireEvent.click(screen.getByText('Select Product'));
    fireEvent.click(screen.getByRole('button', { name: 'Add product' }));
    const submit = screen.getByRole<HTMLButtonElement>('button', { name: 'Evaluate cart' });
    expect(submit.disabled).toBe(true);
    fireEvent.click(screen.getAllByText('Select Product')[1]!);
    fireEvent.change(screen.getAllByRole('spinbutton')[1]!, { target: { value: '2' } });
    fireEvent.change(screen.getByRole('textbox', { name: 'Coupon code (optional)' }), {
      target: { value: ' FIRST, , SECOND, FIRST ' },
    });
    await act(async () => fireEvent.click(submit));
    expect(callErpFunction).toHaveBeenCalledWith(
      'applyPromotions',
      expect.objectContaining({
        items: [
          { product_id: 'p1', quantity: 1 },
          { product_id: 'p1', quantity: 2 },
        ],
        coupons: ['FIRST', 'SECOND'],
      }),
    );
    expect(
      within(screen.getByRole('list', { name: 'Promotions applied' })).getByText(
        'Product 2 · −$20.00',
      ),
    ).toBeTruthy();
    expect(screen.getByText('Summer · Cannot stack')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Remove product 1' }));
    expect(screen.queryByText('Final: $270.00')).toBeNull();
    expect(screen.getByRole<HTMLInputElement>('spinbutton').value).toBe('2');
  });

  it('clears a previous answer when evaluating the same cart fails', async () => {
    callErpFunction
      .mockResolvedValueOnce({ final_total: 90 })
      .mockRejectedValueOnce(new Error('Offline'));
    render(
      <MemoryRouter>
        <PromotionSimulator open onClose={() => undefined} currency="USD" />
      </MemoryRouter>,
    );
    fireEvent.click(screen.getByText('Select Product'));
    const form = screen.getByRole('form', { name: 'Test cart' });
    await act(async () => fireEvent.submit(form));
    expect(screen.getByText('Final: $90.00')).toBeTruthy();
    await act(async () => fireEvent.submit(form));
    expect(screen.queryByText('Final: $90.00')).toBeNull();
  });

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
