// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, expect, it, vi } from 'vitest';
import { resetErpResourcesForTests } from '@erp-platform/api/useErpResource';
import { splitCheckBySeat } from '../lib/posHospitalityApi';
import { SplitCheckSheet } from './SplitCheckSheet';

vi.mock('../lib/posHospitalityApi', async (actual) => ({
  ...(await actual<typeof import('../lib/posHospitalityApi')>()),
  splitCheckBySeat: vi.fn(),
}));

afterEach(() => {
  cleanup();
  resetErpResourcesForTests();
});

it('retries a split that failed and says when the guest count is not used as typed', async () => {
  vi.mocked(splitCheckBySeat)
    .mockRejectedValueOnce(new Error('Down'))
    .mockResolvedValue({
      seats: [{ seat_number: 1, subtotal: 10, tax: 0, total: 10 }],
      total: 10,
    } as unknown as Awaited<ReturnType<typeof splitCheckBySeat>>);
  render(
    <SplitCheckSheet
      items={[{ seat_number: 1, unit_price: 10, tax_rate: 0 }] as never}
      currency="USD"
      pricesIncludeTax={false}
      onClose={vi.fn()}
    />,
  );
  fireEvent.click(await screen.findByRole('button', { name: 'Try again' }));
  expect(await screen.findByText('Seat 1')).toBeTruthy();

  fireEvent.click(screen.getByRole('button', { name: 'Evenly' }));
  fireEvent.change(screen.getByLabelText(/Number of guests/), { target: { value: '150' } });
  expect(await screen.findByText(/The shares below are for 100/)).toBeTruthy();
});
