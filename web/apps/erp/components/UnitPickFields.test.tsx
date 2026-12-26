/**
 * @vitest-environment happy-dom
 */
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';

const getEntity = vi.fn();
const listEntities = vi.fn();
vi.mock('@erp-platform/api/client', () => ({
  getEntity: (...args: unknown[]) => getEntity(...args) as unknown,
  listEntities: (...args: unknown[]) => listEntities(...args) as unknown,
}));
vi.mock('./RefPicker', () => ({
  RefPicker: ({
    value,
    onChange,
  }: {
    value: string;
    onChange: (next: string) => void;
  }) => (
    <input
      aria-label="Warehouse"
      value={value}
      onChange={(e) => onChange(e.target.value)}
    />
  ),
}));

import { EMPTY_UNIT_PICK, unitPickPayload, UnitPickFields } from './UnitPickFields';

beforeEach(() => {
  vi.clearAllMocks();
  invalidateErpResources('entity:');
});
afterEach(cleanup);

describe('UnitPickFields', () => {
  it('omits empty selections from unitPickPayload', () => {
    expect(unitPickPayload(EMPTY_UNIT_PICK)).toEqual({});
    expect(
      unitPickPayload({
        warehouseId: 'wh-1',
        serialNumbers: ['SN-002'],
        batches: [{ batch_number: 'B-9', quantity: 1 }],
      }),
    ).toEqual({
      warehouse_id: 'wh-1',
      serial_numbers: ['SN-002'],
      batches: [{ batch_number: 'B-9', quantity: 1 }],
    });
  });

  it('renders nothing for products that are not serial or batch tracked', async () => {
    getEntity.mockResolvedValue({
      id: 'p-plain',
      track_inventory: true,
      track_serial_numbers: false,
      track_batches: false,
    });
    const { container } = render(
      <UnitPickFields productId="p-plain" value={EMPTY_UNIT_PICK} onChange={vi.fn()} />,
    );
    await waitFor(() => expect(getEntity).toHaveBeenCalledWith('Product', 'p-plain', expect.any(AbortSignal)));
    expect(container.querySelector('select')).toBeNull();
  });

  it('lets staff pick an available serial number or batch', async () => {
    const onChange = vi.fn();
    getEntity.mockResolvedValue({
      id: 'p-tracked',
      track_inventory: true,
      track_serial_numbers: true,
      track_batches: true,
    });
    listEntities.mockImplementation((entity: string) => {
      if (entity === 'SerialNumber') {
        return Promise.resolve({
          items: [
            { id: 's1', serial: 'SN-100' },
            { id: 's2', serial: 'SN-200' },
          ],
          total: 2,
        });
      }
      return Promise.resolve({
        items: [{ id: 'b1', batch_number: 'LOT-A', expiry_date: '2027-01-15', quantity: 5 }],
        total: 1,
      });
    });

    render(<UnitPickFields productId="p-tracked" value={EMPTY_UNIT_PICK} onChange={onChange} />);

    const serialSelect = await screen.findByLabelText('Serial number');
    fireEvent.change(serialSelect, { target: { value: 'SN-200' } });
    expect(onChange).toHaveBeenCalledWith({
      ...EMPTY_UNIT_PICK,
      serialNumbers: ['SN-200'],
    });

    const batchSelect = await screen.findByLabelText('Batch');
    fireEvent.change(batchSelect, { target: { value: 'LOT-A' } });
    expect(onChange).toHaveBeenCalledWith({
      ...EMPTY_UNIT_PICK,
      batches: [{ batch_number: 'LOT-A', quantity: 1 }],
    });
  });
});
