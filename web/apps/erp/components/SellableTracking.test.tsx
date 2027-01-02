/**
 * @vitest-environment happy-dom
 */
import {
  act,
  cleanup,
  fireEvent,
  render,
  renderHook,
  screen,
  waitFor,
} from '@testing-library/react';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import { NO_PICKS } from '@erp/kit/trackingPicks';
import { callErpFunction } from '@erp-platform/api/client';
import { resetErpResourcesForTests } from '@erp-platform/api/useErpResource';
import { TrackingPicker, useSellableTracking } from './SellableTracking';

vi.mock('@erp-platform/api/client', async (original) => ({
  ...(await original<typeof import('@erp-platform/api/client')>()),
  callErpFunction: vi.fn(),
}));

const line = { productId: 'phone', warehouseId: 'main', variantId: '' };
const answer = {
  tracks_serials: true,
  serials: [{ serial_number: 'S500' }],
  serial_count: 1,
  tracks_batches: false,
};
beforeEach(() => {
  resetErpResourcesForTests();
  vi.mocked(callErpFunction).mockReset();
});
afterEach(cleanup);

it('limits outstanding reads while returning one answer per distinct line', async () => {
  const lines = Array.from({ length: 11 }, (_, i) => ({ ...line, productId: String(i) }));
  const pending = Promise.withResolvers<typeof answer>();
  vi.mocked(callErpFunction).mockReturnValue(pending.promise);
  const { result } = renderHook(() => useSellableTracking([...lines, lines[0]!]));
  expect(callErpFunction).toHaveBeenCalledTimes(4);
  pending.resolve(answer);
  await waitFor(() => expect(result.current.data?.size).toBe(11));
  expect(callErpFunction).toHaveBeenCalledTimes(11);
});

it('stops scheduling when a tracking sheet closes', async () => {
  const pending = Promise.withResolvers<typeof answer>();
  vi.mocked(callErpFunction).mockReturnValue(pending.promise);
  const { unmount } = renderHook(() =>
    useSellableTracking(Array.from({ length: 12 }, (_, i) => ({ ...line, productId: String(i) }))),
  );
  unmount();
  await act(async () => pending.resolve(answer));
  expect(callErpFunction).toHaveBeenCalledTimes(4);
});

function openPicker() {
  const onChange = vi.fn();
  const serials = Array.from({ length: 200 }, (_, i) => 'S' + i);
  render(
    <TrackingPicker
      name="Phone"
      line={line}
      quantity={2}
      picks={NO_PICKS}
      chosen={{ serials: ['S1'], batches: [] }}
      options={{ serials, serialCount: 501, batches: null }}
      onChange={onChange}
    />,
  );
  const input = screen.getByLabelText('Find a serial number of Phone');
  for (const value of ['S', 'S5', 'S50', 'S500']) fireEvent.change(input, { target: { value } });
  fireEvent.keyDown(input, { key: 'Enter' });
  return { input, onChange };
}

it('submits one serial lookup for a scan and selects the exact result when it arrives', async () => {
  const pending = Promise.withResolvers<typeof answer>();
  vi.mocked(callErpFunction).mockReturnValue(pending.promise);
  const { input, onChange } = openPicker();
  expect(callErpFunction).toHaveBeenCalledTimes(1);
  expect(callErpFunction).toHaveBeenCalledWith(
    'getSellableTracking',
    expect.objectContaining({ search: 'S500' }),
    expect.anything(),
  );
  expect(onChange).not.toHaveBeenCalled();
  await act(async () => pending.resolve(answer));
  expect(onChange).toHaveBeenCalledTimes(1);
  expect(onChange).toHaveBeenCalledWith({ serials: ['S1', 'S500'], batches: null });
  expect(input).toHaveProperty('value', '');
});

it('discards a pending scan when the operator changes the search', async () => {
  const pending = Promise.withResolvers<typeof answer>();
  vi.mocked(callErpFunction).mockReturnValue(pending.promise);
  const { input, onChange } = openPicker();
  fireEvent.change(input, { target: { value: 'new' } });
  await act(async () => pending.resolve(answer));
  expect(onChange).not.toHaveBeenCalled();
  expect(input).toHaveProperty('value', 'new');
});
