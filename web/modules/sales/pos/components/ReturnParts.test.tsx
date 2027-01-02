// @vitest-environment happy-dom
import { act, cleanup, fireEvent, render, screen } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { useState } from 'react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { measuredUnit } from '../lib/measured';
import type { ReturnPick, SaleLine } from '../lib/returns';
import {
  CardRefundConfirm,
  RefundPreview,
  ReturnDone,
  ReturnLineList,
  ReturnPolicyNote,
} from './ReturnParts';

afterEach(cleanup);

const money = (n: number) => `EGP ${n.toFixed(2)}`;
const line: SaleLine = {
  index: 0,
  productId: 'p1',
  variantId: '',
  name: 'Mug',
  sold: 2,
  returned: 0,
  returnable: 2,
  unitPrice: 5,
};
const pick = (patch: Partial<ReturnPick> = {}): ReturnPick => ({
  index: 0,
  quantity: 1,
  reason: '',
  condition: 'resellable',
  restock: true,
  ...patch,
});

describe('ReturnPolicyNote', () => {
  it('shows a block as an alert, a restocking fee as a note, and nothing otherwise', () => {
    const { rerender, container } = render(
      <MemoryRouter>
        <ReturnPolicyNote
          policy={{ allowed: false, restockingFeePct: 0, rejectionReason: '', usedLogic: true }}
        />
      </MemoryRouter>,
    );
    expect(screen.getByRole('alert').textContent).toMatch(/Store return policy blocks/);
    rerender(
      <MemoryRouter>
        <ReturnPolicyNote
          policy={{ allowed: true, restockingFeePct: 12.5, rejectionReason: '', usedLogic: true }}
        />
      </MemoryRouter>,
    );
    expect(screen.getByText(/12.5% restocking fee applies/)).toBeTruthy();
    rerender(
      <MemoryRouter>
        <ReturnPolicyNote
          policy={{ allowed: true, restockingFeePct: 0, rejectionReason: '', usedLogic: true }}
        />
      </MemoryRouter>,
    );
    expect(container.textContent).toBe('');
  });
});

describe('RefundPreview', () => {
  it('shows the goods before the restocking fee, so the lines add up to the refund', () => {
    const { container } = render(
      <RefundPreview
        preview={{
          valid: true,
          reason: '',
          reasonCode: '',
          issues: [],
          subtotal: 85,
          tax: 8.5,
          fee: 15,
          net: 93.5,
          needsApproval: false,
        }}
        error={null}
        money={money}
        onRetry={vi.fn()}
      />,
    );
    const amounts = [...container.querySelectorAll('dd')].map((dd) => dd.textContent);
    expect(amounts).toEqual(['EGP 100.00', 'EGP 8.50', '−EGP 15.00', 'EGP 93.50']);
  });
});

describe('CardRefundConfirm', () => {
  it('asks for the terminal reference once the card refund is confirmed', () => {
    const onDone = vi.fn();
    const { rerender } = render(
      <CardRefundConfirm done={false} reference="" onDone={onDone} onReference={vi.fn()} />,
    );
    expect(screen.queryByLabelText('Terminal reference')).toBeNull();
    fireEvent.click(screen.getByLabelText('I refunded the card part on the card terminal'));
    expect(onDone).toHaveBeenCalledWith(true);
    rerender(<CardRefundConfirm done reference="" onDone={onDone} onReference={vi.fn()} />);
    expect(screen.getByLabelText('Terminal reference')).toBeTruthy();
  });
});

describe('ReturnLineList quantity', () => {
  it('keeps a weighed line between nothing and what can still come back', () => {
    const onChange = vi.fn();
    const weighed: SaleLine = { ...line, name: 'Cheese', sold: 0.75, returnable: 0.75 };
    const { rerender } = render(
      <ReturnLineList lines={[weighed]} picks={[]} money={money} onChange={onChange} />,
    );
    fireEvent.click(screen.getByRole('button', { name: 'One more Cheese' }));
    expect(onChange).toHaveBeenLastCalledWith(0, { quantity: 0.75 });
    rerender(
      <ReturnLineList
        lines={[weighed]}
        picks={[pick({ quantity: 0.75 })]}
        money={money}
        onChange={onChange}
      />,
    );
    fireEvent.click(screen.getByRole('button', { name: 'One less Cheese' }));
    expect(onChange).toHaveBeenLastCalledWith(0, { quantity: 0 });
  });

  it('takes back part of a weighed line, never more than was sold', () => {
    const onChange = vi.fn();
    const weighed: SaleLine = { ...line, name: 'Cheese', sold: 0.75, returnable: 0.75 };
    render(<ReturnLineList lines={[weighed]} picks={[]} money={money} onChange={onChange} />);
    const box = screen.getByRole('textbox', { name: 'How much Cheese comes back' });
    fireEvent.change(box, { target: { value: '0.25' } });
    fireEvent.blur(box);
    expect(onChange).toHaveBeenLastCalledWith(0, { quantity: 0.25 });
  });

  it('types a weighed line in grams, also when whole kilos were sold', () => {
    const onChange = vi.fn();
    const units = new Map([['p1', measuredUnit('kg')!]]);
    const kilo: SaleLine = { ...line, name: 'Cumin', sold: 1, returnable: 1 };
    render(
      <ReturnLineList lines={[kilo]} picks={[]} units={units} money={money} onChange={onChange} />,
    );
    expect(screen.getByText(/per kg · sold 1 kg/)).toBeTruthy();
    expect(screen.getByText(/1 kg remaining/)).toBeTruthy();
    const box = screen.getByRole('textbox', { name: 'How much Cumin comes back, in g' });
    fireEvent.change(box, { target: { value: '250' } });
    fireEvent.blur(box);
    expect(onChange).toHaveBeenLastCalledWith(0, { quantity: 0.25 });
  });

  it('takes a weight after a pause, without leaving the box', () => {
    vi.useFakeTimers();
    const onChange = vi.fn();
    render(
      <ReturnLineList
        lines={[{ ...line, name: 'Cumin', sold: 0.5, returnable: 0.5 }]}
        picks={[]}
        units={new Map([['p1', measuredUnit('kg')!]])}
        money={money}
        onChange={onChange}
      />,
    );
    const box = screen.getByRole('textbox', { name: /How much Cumin/ });
    fireEvent.change(box, { target: { value: '10' } });
    act(() => vi.advanceTimersByTime(300));
    fireEvent.change(box, { target: { value: '100' } });
    act(() => vi.advanceTimersByTime(700));
    vi.useRealTimers();
    expect(onChange.mock.calls).toEqual([[0, { quantity: 0.1 }]]);
  });

  it('refuses more than was sold instead of refunding all of it', () => {
    function Lines() {
      const [quantity, setQuantity] = useState(0.25);
      return (
        <>
          <ReturnLineList
            lines={[{ ...line, name: 'Cumin', sold: 0.5, returnable: 0.5 }]}
            picks={[pick({ quantity })]}
            units={new Map([['p1', measuredUnit('kg')!]])}
            money={money}
            onChange={(_, patch) => setQuantity(patch.quantity ?? quantity)}
          />
          <output>{quantity}</output>
        </>
      );
    }
    render(<Lines />);
    const box = screen.getByRole<HTMLInputElement>('textbox', { name: /How much Cumin/ });
    expect(box.value).toBe('250');
    fireEvent.change(box, { target: { value: '750' } });
    fireEvent.blur(box);
    expect(screen.getByRole('alert').textContent).toBe('Only 500 g can come back.');
    expect(screen.getByRole('status').textContent).toBe('0');
    expect(box.value).toBe('750');
    fireEvent.change(box, { target: { value: '500' } });
    fireEvent.blur(box);
    expect(screen.queryByRole('alert')).toBeNull();
    expect(screen.getByRole('status').textContent).toBe('0.5');
  });
});

describe('ReturnLineList restock switch', () => {
  it('turns restocking off, and stays off for goods that cannot go back on the shelf', () => {
    const onChange = vi.fn();
    const { rerender } = render(
      <ReturnLineList lines={[line]} picks={[pick()]} money={money} onChange={onChange} />,
    );
    const restock = screen.getByRole('switch', { name: 'Back on the shelf' });
    expect(restock.getAttribute('aria-checked')).toBe('true');
    fireEvent.click(restock);
    expect(onChange).toHaveBeenCalledWith(0, { restock: false });
    rerender(
      <ReturnLineList
        lines={[line]}
        picks={[pick({ condition: 'damaged' })]}
        money={money}
        onChange={onChange}
      />,
    );
    const off = screen.getByRole('switch', { name: 'Back on the shelf' });
    expect(off.getAttribute('aria-checked')).toBe('false');
    expect((off as HTMLButtonElement).disabled).toBe(true);
  });
});

describe('ReturnDone', () => {
  it("hands back only the server's cash part: a points share goes back as points", () => {
    render(
      <ReturnDone
        money={money}
        done={{
          returnId: 'r1',
          number: 'RET-1',
          net: 10,
          refunds: [
            { method: 'loyalty_points', amount: 2.5, status: 'completed' },
            { method: 'cash', amount: 7.5, status: 'completed' },
          ],
        }}
      />,
    );
    expect(screen.getByText('Points back to the loyalty account')).toBeTruthy();
    expect(screen.getByText('Cash from the drawer')).toBeTruthy();
    expect(screen.getByText('Hand EGP 7.50 back from this till’s drawer.')).toBeTruthy();
    expect(screen.getByText(/EGP 2\.50 of it was paid with points/)).toBeTruthy();
  });

  it('asks for no cash when the server paid none', () => {
    render(
      <ReturnDone
        money={money}
        done={{
          number: 'RET-2',
          net: 4,
          refunds: [{ method: 'store_credit', amount: 4, status: 'completed' }],
        }}
      />,
    );
    expect(screen.getByText('Store credit')).toBeTruthy();
    expect(screen.queryByText(/drawer/)).toBeNull();
  });
});
