// @vitest-environment happy-dom
import { fireEvent, render, screen, cleanup, waitFor } from '@testing-library/react';
import { afterEach, expect, it, vi } from 'vitest';
import { MemoryRouter } from 'react-router-dom';
import { callErpFunction } from '@erp-platform/api/client';
import { resetErpResourcesForTests } from '@erp-platform/api/useErpResource';
import type { UnitPickSelection } from '@erp/components/UnitPickFields';
import AppointmentUnitsAction from './AppointmentUnitsAction';

vi.mock('@erp-platform/api/client', async (original) => ({
  ...(await original<typeof import('@erp-platform/api/client')>()),
  getEntity: vi.fn(async (entity: string) =>
    entity === 'BookingService' ? { product_id: 'p1' } : { track_batches: true },
  ),
  callErpFunction: vi.fn(async () => ({})),
}));
vi.mock('@erp/components/UnitPickFields', async (original) => ({
  ...(await original<typeof import('@erp/components/UnitPickFields')>()),
  UnitPickFields: ({ onChange }: { onChange: (s: UnitPickSelection) => void }) => (
    <button
      type="button"
      tabIndex={0}
      onClick={() =>
        onChange({
          warehouseId: 'W1',
          serialNumbers: [],
          batches: [{ batch_number: 'LOT-2', quantity: 1 }],
        })
      }
    >
      Select LOT-2
    </button>
  ),
}));
afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
  resetErpResourcesForTests();
});
it('previews the billing outcome, resets and restores the chosen stock, and copies the exact reviewed allocation', async () => {
  const copy = vi.spyOn(navigator.clipboard, 'writeText').mockResolvedValue(undefined);
  render(
    <MemoryRouter>
      <AppointmentUnitsAction
        entity="Appointment"
        recordId="a1"
        record={{ id: 'a1', status: 'completed', service_id: 's1' }}
        onClose={vi.fn()}
        onChanged={vi.fn()}
      />
    </MemoryRouter>,
  );
  fireEvent.click(await screen.findByRole('button', { name: 'Bill with picked unit' }));
  const click = (name: string) =>
    fireEvent.click(screen.getByRole('button', { name, exact: true }));
  click('Select LOT-2');
  click('Use automatic allocation');
  click('Review billing');
  expect(screen.getByText(/Automatic stock allocation/)).toBeTruthy();
  click('Edit selection');
  click('Undo reset');
  click('Review billing');
  expect(screen.getByText(/Batch: LOT-2 × 1/)).toBeTruthy();
  expect(callErpFunction).not.toHaveBeenCalled();
  click('Copy billing summary');
  await waitFor(() =>
    expect(copy).toHaveBeenCalledWith(
      'Appointment a1\nBill completed booking\nWarehouse: W1\nBatch: LOT-2 × 1',
    ),
  );
  const submit = screen.getByRole('button', { name: 'Bill booking' });
  fireEvent.click(submit);
  fireEvent.click(submit);
  expect(callErpFunction).toHaveBeenCalledTimes(1);
  expect(callErpFunction).toHaveBeenCalledWith('billBooking', {
    id: 'a1',
    warehouse_id: 'W1',
    batches: [{ batch_number: 'LOT-2', quantity: 1 }],
  });
});
