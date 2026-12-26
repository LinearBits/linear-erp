// @vitest-environment happy-dom
import { act, cleanup, fireEvent, render, screen } from '@testing-library/react';
import { MemoryRouter, Route, Routes } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { OrderVisit } from './orderApi';
import { OrderVisitPage } from './OrderVisitPage';

const api = vi.hoisted(() => ({ fetchOrderVisit: vi.fn(), cancelOrderVisit: vi.fn() }));
vi.mock('./orderApi', () => api);

const later = '2027-03-01T19:00:00+02:00';
const visit = (extra: Partial<OrderVisit> = {}): OrderVisit => ({
  lines: [{ name: 'Burger', quantity: 1, gross: 130 }],
  currency: 'USD',
  prices_include_tax: true,
  subtotal: 130,
  service_charge: 0,
  tax: 0,
  total: 130,
  missing: 0,
  company: { name: 'Nile Grill', time_zone: 'Africa/Cairo' },
  number: 'WEB-7',
  status: 'new',
  order_type: 'takeaway',
  ...extra,
});

type Permission = 'default' | 'granted' | 'denied';
function browser(permission: Permission, answer: Permission = permission) {
  const shown: { title: string; body?: string }[] = [];
  const ask = vi.fn(() => {
    Fake.permission = answer;
    return Promise.resolve(answer);
  });
  class Fake {
    static permission: Permission = permission;
    static requestPermission = ask;
    onclick: (() => void) | null = null;
    constructor(title: string, options?: NotificationOptions) {
      shown.push({ title, body: options?.body });
    }
    close() {}
  }
  vi.stubGlobal('Notification', Fake);
  return { shown, ask };
}

function setVisible(state: 'visible' | 'hidden') {
  Object.defineProperty(document, 'visibilityState', { configurable: true, value: state });
  document.dispatchEvent(new Event('visibilitychange'));
}

let opened = 0;
/** Each test follows an order of its own: what was read is kept by token. */
const open = () =>
  render(
    <MemoryRouter initialEntries={[`/erp/order/status#alerts-token-${++opened}`]}>
      <Routes>
        <Route path="/erp/order/status" element={<OrderVisitPage />} />
      </Routes>
    </MemoryRouter>,
  );
const pass = (ms: number) => act(async () => vi.advanceTimersByTimeAsync(ms + 5));
const button = () => screen.queryByRole('button', { name: 'Tell me when it’s ready' });

beforeEach(() => {
  vi.useFakeTimers();
  window.localStorage.clear();
  api.fetchOrderVisit.mockResolvedValue(visit());
});
afterEach(() => {
  cleanup();
  setVisible('visible');
  vi.useRealTimers();
  vi.unstubAllGlobals();
  vi.clearAllMocks();
});

describe('a guest who looks away from their order', () => {
  it('is asked for permission only on pressing the button, and notified when it changes', async () => {
    const { ask, shown } = browser('default', 'granted');
    open();
    await pass(0);
    expect(ask).not.toHaveBeenCalled();
    fireEvent.click(button()!);
    await pass(0);
    expect(ask).toHaveBeenCalledTimes(1);
    expect(screen.getByText(/This browser notifies you when your order changes/)).toBeTruthy();

    // On screen the page itself says it.
    api.fetchOrderVisit.mockResolvedValue(visit({ status: 'accepted', ready_at: later }));
    await pass(20_000);
    expect(screen.getByText('Your order is being prepared')).toBeTruthy();
    expect(shown).toHaveLength(0);

    act(() => setVisible('hidden'));
    api.fetchOrderVisit.mockResolvedValue(visit({ status: 'ready' }));
    await pass(20_000);
    expect(shown).toEqual([
      { title: 'Nile Grill: Your order is ready', body: 'You can collect it now.' },
    ]);
    expect(document.title).toBe('● Your order is ready');
    // The same news is told once.
    await pass(40_000);
    expect(shown).toHaveLength(1);

    act(() => setVisible('visible'));
    expect(document.title).not.toContain('●');

    fireEvent.click(screen.getByRole('button', { name: 'Turn off' }));
    expect(button()).toBeTruthy();
  });

  it('is not looked for out of sight, nor notified, without asking for it', async () => {
    const { ask, shown } = browser('granted');
    open();
    await pass(0);
    act(() => setVisible('hidden'));
    const looks = api.fetchOrderVisit.mock.calls.length;
    api.fetchOrderVisit.mockResolvedValue(visit({ status: 'declined', reason: 'Out of bread.' }));
    await pass(60_000);
    expect(api.fetchOrderVisit).toHaveBeenCalledTimes(looks);
    expect(shown).toHaveLength(0);
    expect(ask).not.toHaveBeenCalled();
  });

  it('is told why when the browser blocks notifications, and nothing breaks', async () => {
    const { shown } = browser('default', 'denied');
    open();
    await pass(0);
    fireEvent.click(button()!);
    await pass(0);
    expect(screen.getByText(/Your browser blocks notifications from this site/)).toBeTruthy();
    act(() => setVisible('hidden'));
    api.fetchOrderVisit.mockResolvedValue(visit({ status: 'ready' }));
    act(() => setVisible('visible'));
    await pass(20_000);
    expect(screen.getByText('Your order is ready')).toBeTruthy();
    expect(shown).toHaveLength(0);
  });

  it('sees no button in a browser without notifications, or once the order is over', async () => {
    vi.stubGlobal('Notification', undefined);
    Reflect.deleteProperty(window, 'Notification');
    open();
    await pass(0);
    expect(screen.getByText('We received your order')).toBeTruthy();
    expect(button()).toBeNull();
    cleanup();

    browser('default');
    api.fetchOrderVisit.mockResolvedValue(visit({ status: 'completed' }));
    open();
    await pass(0);
    expect(screen.getByText('Your order was handed over')).toBeTruthy();
    expect(button()).toBeNull();
  });
});
