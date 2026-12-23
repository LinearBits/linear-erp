// @vitest-environment happy-dom
import { useState } from 'react';
import { act, cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { resetErpResourcesForTests } from '@erp-platform/api/useErpResource';
import type { CartLine } from '../lib/cart';
import { useLineUnits } from './useLineUnits';
import { UnitsSheet } from './UnitsSheet';

const mocks = vi.hoisted(() => ({
  call: vi.fn(),
  scan: null as ((code: string) => void) | null,
}));
vi.mock('@erp-platform/api/client', () => ({ callErpFunction: mocks.call }));
vi.mock('../lib/useTillDevice', () => ({
  useWedgeScanner: (onScan: (code: string) => void) => {
    mocks.scan = onScan;
  },
}));

const PHONE: CartLine = {
  key: 'phone:',
  productId: 'phone',
  name: 'Phone',
  quantity: 2,
  tax: null,
  tracks: 'serial',
};
const MILK: CartLine = { ...PHONE, key: 'milk:', productId: 'milk', name: 'Milk', tracks: 'batch' };

const onClose = vi.fn();
let seen: ReturnType<typeof useLineUnits>;
function Till({ line, online = true }: { readonly line: CartLine; readonly online?: boolean }) {
  const [lines, setLines] = useState<readonly CartLine[]>([line]);
  seen = useLineUnits({ lines, warehouseId: 'w1', online });
  return (
    <UnitsSheet
      line={lines[0]!}
      units={seen}
      onPicks={(key, picks) =>
        setLines((now) => now.map((l) => (l.key === key ? { ...l, picks } : l)))
      }
      onClose={onClose}
    />
  );
}

beforeEach(() => {
  resetErpResourcesForTests();
  mocks.call.mockImplementation((name: string, input: Record<string, unknown>) => {
    if (name === 'lookupBarcode')
      return Promise.resolve({
        matches: [
          { entityType: 'serial', label: input['barcode'], sublabel: 'sold', product_id: 'phone' },
        ],
      });
    return Promise.resolve(
      input['product_id'] === 'phone'
        ? {
            tracks_serials: true,
            tracks_batches: false,
            serials: [{ serial_number: 'S-01' }, { serial_number: 'S-02' }],
            serial_count: 2,
            batches: [],
          }
        : {
            tracks_serials: false,
            tracks_batches: true,
            serials: [],
            serial_count: 0,
            batches: [
              { batch_number: 'M1', expiry_date: '2027-01-01', quantity: 1 },
              { batch_number: 'M2', expiry_date: '', quantity: 9 },
            ],
          },
    );
  });
});
afterEach(() => {
  cleanup();
  vi.clearAllMocks();
});

describe('choosing the units a till line sells', () => {
  it('ticks what is scanned, and says why a unit cannot be sold', async () => {
    render(<Till line={PHONE} />);
    await screen.findByRole('checkbox', { name: 'S-01' });
    const done = screen.getByRole<HTMLButtonElement>('button', { name: 'Done' });
    expect(done.disabled).toBe(true);
    expect(seen.unsettled()?.key).toBe('phone:');
    act(() => mocks.scan?.('S-01'));
    act(() => mocks.scan?.('S-01'));
    expect(screen.getByRole('status').textContent).toMatch(/S-01 is already chosen/);
    await act(async () => mocks.scan?.('S-09'));
    await waitFor(() =>
      expect(screen.getByRole('status').textContent).toBe('Serial number S-09 was already sold.'),
    );
    fireEvent.click(screen.getByRole('checkbox', { name: 'S-02' }));
    expect(done.disabled).toBe(false);
    expect(seen.unsettled()).toBeNull();
    expect(seen.payloadOf(seen.unitsOf('phone:') ? PHONE : MILK)).toEqual({
      serial_numbers: ['S-01', 'S-02'],
    });
    fireEvent.click(done);
    expect(onClose).toHaveBeenCalledTimes(1);
  });

  it('takes the earliest batches without asking', async () => {
    render(<Till line={MILK} />);
    await screen.findByLabelText('Quantity from batch M1, Milk');
    expect(seen.unsettled()).toBeNull();
    expect(seen.payloadOf(MILK)).toEqual({
      batches: [
        { batch_number: 'M1', quantity: 1 },
        { batch_number: 'M2', quantity: 1 },
      ],
    });
    expect(seen.textOf(MILK)).toBe('Batch M1 × 1, M2 × 1');
  });

  it('sells nothing tracked without a connection, and says so', () => {
    render(<Till line={PHONE} online={false} />);
    expect(mocks.call).not.toHaveBeenCalled();
    expect(seen.blocked).toMatch(/only with a connection/);
    expect(seen.problemOf(PHONE)).toBe('Needs a connection');
    expect(screen.getByText(/only with a connection/)).toBeTruthy();
  });
});
