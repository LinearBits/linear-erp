// @vitest-environment happy-dom
import { act, cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { MemoryRouter, Route, Routes } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { ErpApiError } from '@erp-platform/api/http';
import type { OrderPage, OrderRequest, OrderVisit, PricedOrder, QuoteLine } from './orderApi';
import {
  addLine,
  choiceProblem,
  onTheMenu,
  readBasket,
  setQuantity,
  toggleOption,
  unitPrice,
} from './orderBasket';
import { OrderGuestPage } from './OrderGuestPage';
import { OrderVisitPage } from './OrderVisitPage';

/** A page that was closed lets go of what it read a tick later. */
const closed = () => new Promise((resolve) => setTimeout(resolve, 5));

const api = vi.hoisted(() => ({
  fetchOrderPage: vi.fn(),
  quoteOrder: vi.fn(),
  sendOrder: vi.fn(),
  fetchOrderVisit: vi.fn(),
  cancelOrderVisit: vi.fn(),
}));
vi.mock('./orderApi', () => api);

const company = { name: 'Nile Grill', phone: '555 0100', time_zone: 'Africa/Cairo' };
const later = '2027-03-01T19:00:00+02:00';
const page: OrderPage = {
  company,
  currency: 'USD',
  prices_include_tax: true,
  message: 'Ring the bell.',
  takeaway: true,
  delivery: true,
  delivery_fee: 15,
  min_order: 50,
  prep_minutes: 20,
  open_now: true,
  times: [later],
  categories: [{ id: 'mains', name: 'Mains' }],
  items: [
    {
      id: 'burger',
      name: 'Burger',
      category_id: 'mains',
      price: 100,
      group_ids: ['size', 'extras'],
    },
    { id: 'soup', name: 'Soup', category_id: 'mains', price: 40 },
    { id: 'fish', name: 'Fish', category_id: 'mains', price: 90, sold_out: true },
  ],
  groups: [
    {
      id: 'size',
      name: 'Size',
      min: 1,
      max: 1,
      options: [
        { id: 'regular', name: 'Regular', price: 0 },
        { id: 'large', name: 'Large', price: 30 },
      ],
    },
    {
      id: 'extras',
      name: 'Extras',
      min: 0,
      max: 2,
      options: [
        { id: 'cheese', name: 'Cheese', price: 10 },
        { id: 'bacon', name: 'Bacon', price: 20 },
        { id: 'egg', name: 'Egg', price: 5 },
      ],
    },
  ],
};
const priced = (total: number, extra: Partial<PricedOrder> = {}): PricedOrder => ({
  lines: [],
  currency: 'USD',
  prices_include_tax: true,
  subtotal: total,
  service_charge: 0,
  tax: 0,
  total,
  missing: 0,
  ...extra,
});
const visit = (extra: Partial<OrderVisit> = {}): OrderVisit => ({
  ...priced(130),
  company,
  number: 'WEB-7',
  status: 'new',
  order_type: 'takeaway',
  lines: [{ name: 'Burger', quantity: 1, gross: 130, modifiers: [{ id: 'large', name: 'Large' }] }],
  ...extra,
});

const open = (path: string) =>
  render(
    <MemoryRouter initialEntries={[path]}>
      <Routes>
        <Route path="/erp/order/status" element={<OrderVisitPage />} />
        <Route path="/erp/order/:link" element={<OrderGuestPage />} />
      </Routes>
    </MemoryRouter>,
  );
const press = (name: string | RegExp) => fireEvent.click(screen.getByRole('button', { name }));
const type = (label: RegExp, value: string) =>
  fireEvent.change(screen.getByLabelText(label), { target: { value } });

/** Puts a large burger in the basket. */
async function orderBurger() {
  fireEvent.click(await screen.findByRole('button', { name: /^Burger/ }));
  fireEvent.click(screen.getByRole('radio', { name: /Large/ }));
  press(/^Add to the basket/);
}

beforeEach(() => {
  sessionStorage.clear();
  api.fetchOrderPage.mockResolvedValue(page);
  api.quoteOrder.mockResolvedValue(priced(130));
  api.fetchOrderVisit.mockResolvedValue(visit());
});
afterEach(() => {
  cleanup();
  vi.useRealTimers();
  vi.clearAllMocks();
});

describe('the ordering page', () => {
  it('asks for what the dish needs, then sends the order at the price the server gave', async () => {
    api.sendOrder.mockResolvedValue(visit({ token: 'secret-token' }));
    open('/erp/order/abcdefghijkl');
    fireEvent.click(await screen.findByRole('button', { name: /^Burger/ }));
    press(/^Add to the basket/);
    expect(screen.getByText('Choose at least 1 of Size.')).toBeTruthy();
    fireEvent.click(screen.getByRole('radio', { name: /Large/ }));
    fireEvent.click(screen.getByRole('checkbox', { name: /Cheese/ }));
    fireEvent.click(screen.getByRole('checkbox', { name: /Bacon/ }));
    expect(screen.getByRole('checkbox', { name: /Egg/ })).toHaveProperty('disabled', true);
    fireEvent.click(screen.getByRole('checkbox', { name: /Bacon/ }));
    press(/^Add to the basket · \$140/);

    expect(screen.getByText('You pay when you collect.')).toBeTruthy();
    type(/^Name/, 'Nour');
    type(/^Phone/, '0100');
    fireEvent.click(await screen.findByRole('button', { name: 'Send the order · $130.00' }));
    await screen.findByText('We received your order');
    const [link, body] = api.sendOrder.mock.calls[0] as [string, OrderRequest];
    expect(link).toBe('abcdefghijkl');
    expect(body).toMatchObject({
      order_type: 'takeaway',
      total: 130,
      wanted_at: '',
      name: 'Nour',
      phone: '0100',
      address: '',
      website: '',
      lines: [
        {
          product_id: 'burger',
          variant_id: '',
          quantity: 1,
          option_ids: ['large', 'cheese'],
          note: '',
        },
      ],
    });
    expect(body.lines[0]).not.toHaveProperty('key');
    expect(body.request_id).toMatch(/^[0-9a-f]{48}$/);
    expect(api.fetchOrderVisit).toHaveBeenCalledWith('secret-token', expect.anything());
    expect(readBasket('abcdefghijkl')).toBeNull();
  });

  it('asks for an address on delivery, and takes a later time', async () => {
    api.sendOrder.mockResolvedValue(visit({ token: 't' }));
    open('/erp/order/abcdefghijkl');
    await orderBurger();
    press('Deliver it');
    expect(screen.getByText('You pay on delivery.')).toBeTruthy();
    type(/^Name/, 'Nour');
    type(/^Phone/, '0100');
    type(/^Address/, '12 Nile Street');
    type(/^Deliver at/, later);
    fireEvent.click(await screen.findByRole('button', { name: 'Send the order · $130.00' }));
    await waitFor(() => expect(api.sendOrder).toHaveBeenCalled());
    expect(api.sendOrder.mock.calls[0]?.[1]).toMatchObject({
      order_type: 'delivery',
      address: '12 Nile Street',
      wanted_at: later,
    });
  });

  it('keeps the order the same one when it is sent again after a lost answer', async () => {
    api.sendOrder.mockRejectedValueOnce(new TypeError('Failed to fetch'));
    api.sendOrder.mockResolvedValueOnce(visit({ token: 't' }));
    open('/erp/order/abcdefghijkl');
    await orderBurger();
    type(/^Name/, 'Nour');
    type(/^Phone/, '0100');
    fireEvent.click(await screen.findByRole('button', { name: 'Send the order · $130.00' }));
    await screen.findByRole('alert');
    press('Send the order · $130.00');
    await screen.findByText('We received your order');
    const ids = api.sendOrder.mock.calls.map(([, body]) => (body as OrderRequest).request_id);
    expect(ids).toHaveLength(2);
    expect(ids[0]).toBe(ids[1]);
  });

  it('shows the new total and waits for the guest when the price changed', async () => {
    api.sendOrder.mockRejectedValueOnce(
      new ErpApiError('The price changed. Please look at the new total.', 409, 'conflict', {
        reason: 'price_changed',
        total: 150,
      }),
    );
    open('/erp/order/abcdefghijkl');
    await orderBurger();
    type(/^Name/, 'Nour');
    type(/^Phone/, '0100');
    const send = await screen.findByRole('button', { name: 'Send the order · $130.00' });
    api.quoteOrder.mockResolvedValue(priced(150));
    fireEvent.click(send);
    await screen.findByText('The price changed. Please look at the new total.');
    await screen.findByRole('button', { name: 'Send the order · $150.00' });
    expect(api.sendOrder).toHaveBeenCalledTimes(1);
  });

  it('takes what left the menu out of the basket and says so', async () => {
    open('/erp/order/abcdefghijkl');
    await orderBurger();
    await screen.findByRole('button', { name: 'Send the order · $130.00' });
    api.quoteOrder.mockRejectedValueOnce(
      new ErpApiError('Burger is sold out.', 422, 'validation', { reason: 'menu_changed' }),
    );
    api.fetchOrderPage.mockResolvedValue({
      ...page,
      items: page.items.map((item) => (item.id === 'burger' ? { ...item, sold_out: true } : item)),
    });
    press('One more of Burger');
    await screen.findByText(/something is no longer in your basket/);
    expect(screen.queryByRole('button', { name: /^Send the order/ })).toBeNull();
    expect(readBasket('abcdefghijkl')).toBeNull();
  });

  it('holds back an order that is too small', async () => {
    api.quoteOrder.mockResolvedValue(priced(40, { missing: 10 }));
    open('/erp/order/abcdefghijkl');
    fireEvent.click(await screen.findByRole('button', { name: /^Soup/ }));
    press(/^Add to the basket/);
    await screen.findByText('The smallest order is $50.00. Add $10.00 more.');
    expect(screen.getByRole('button', { name: /^Send the order/ })).toHaveProperty(
      'disabled',
      true,
    );
  });

  it('takes orders for later only while closed, and none without a time', async () => {
    api.fetchOrderPage.mockResolvedValue({ ...page, open_now: false });
    open('/erp/order/abcdefghijkl');
    await screen.findByText('We are closed right now. You can order for later.');
    await orderBurger();
    const when = screen.getByLabelText(/^Ready at/);
    expect(when).toHaveProperty('required', true);
    expect(within(when).queryByText('As soon as possible')).toBeNull();
    cleanup();
    await closed();
    sessionStorage.clear();
    api.fetchOrderPage.mockResolvedValue({ ...page, open_now: false, times: [] });
    open('/erp/order/abcdefghijkl');
    await screen.findByText(/take no orders for the next 24 hours/);
    expect(screen.getByRole('button', { name: /^Burger/ })).toHaveProperty('disabled', true);
  });

  it('holds back submission until Turnstile passes when configured', async () => {
    api.fetchOrderPage.mockResolvedValue({ ...page, turnstile_site_key: 'site-key-123' });
    open('/erp/order/abcdefghijkl');
    await orderBurger();
    expect(await screen.findByTestId('online-order-turnstile')).toBeTruthy();
    expect(await screen.findByRole('button', { name: 'Send the order · $130.00' })).toHaveProperty(
      'disabled',
      true,
    );
  });

  it('shows a retryable error when Turnstile script fails to load and forwards token when verified', async () => {
    api.fetchOrderPage.mockResolvedValue({ ...page, turnstile_site_key: 'site-key-123' });
    open('/erp/order/abcdefghijkl');
    await orderBurger();
    const script = document.querySelector<HTMLScriptElement>(
      'script[src^="https://challenges.cloudflare.com/turnstile"]',
    );
    expect(script).toBeTruthy();
    act(() => {
      script?.dispatchEvent(new Event('error'));
    });
    expect(await screen.findByRole('alert')).toBeTruthy();
    expect(
      document.querySelector('script[src^="https://challenges.cloudflare.com/turnstile"]'),
    ).toBeNull();

    // Retry re-appends the script; simulate Turnstile completing verification.
    let savedCallback: ((token: string) => void) | undefined;
    let savedExpired: (() => void) | undefined;
    (window as { turnstile?: unknown }).turnstile = {
      render: (
        _el: HTMLElement,
        opts: { callback?: (t: string) => void; 'expired-callback'?: () => void },
      ) => {
        savedCallback = opts.callback;
        savedExpired = opts['expired-callback'];
        return 'widget-1';
      },
      reset: () => {},
      remove: () => {},
    };
    try {
      fireEvent.click(screen.getByRole('button', { name: 'Retry verification' }));
      act(() => savedCallback?.('tok-verified-1'));
      const sendBtn = await screen.findByRole('button', { name: 'Send the order · $130.00' });
      expect(sendBtn).toHaveProperty('disabled', false);
      act(() => savedExpired?.());
      expect(sendBtn).toHaveProperty('disabled', true);
      act(() => savedCallback?.('tok-verified-2'));
      fireEvent.change(screen.getByLabelText(/^Name/), { target: { value: 'Sam' } });
      fireEvent.change(screen.getByLabelText(/^Phone/), { target: { value: '555-0100' } });
      fireEvent.click(sendBtn);
      await waitFor(() =>
        expect(api.sendOrder).toHaveBeenCalledWith(
          'abcdefghijkl',
          expect.objectContaining({ turnstile_token: 'tok-verified-2' }),
        ),
      );
    } finally {
      delete (window as { turnstile?: unknown }).turnstile;
    }
  });

  it('marks what is sold out, and says when the page is gone', async () => {
    open('/erp/order/abcdefghijkl');
    expect(await screen.findByRole('button', { name: /^Fish/ })).toHaveProperty('disabled', true);
    cleanup();
    await closed();
    api.fetchOrderPage.mockRejectedValue(
      new ErpApiError('This page is not available.', 404, 'not_found'),
    );
    open('/erp/order/abcdefghijkl');
    await screen.findByText('This page is not available.');
  });
});

describe('the guest’s order', () => {
  it('follows the order by itself until it is over', async () => {
    vi.useFakeTimers();
    const pass = (ms: number) => act(async () => vi.advanceTimersByTimeAsync(ms + 5));
    open('/erp/order/status#secret-token');
    await pass(0);
    expect(screen.getByText('We received your order')).toBeTruthy();
    api.fetchOrderVisit.mockResolvedValue(visit({ status: 'accepted', ready_at: later }));
    await pass(20_000);
    expect(screen.getByText('Your order is being prepared')).toBeTruthy();
    expect(screen.queryByRole('button', { name: 'Cancel the order' })).toBeNull();
    api.fetchOrderVisit.mockResolvedValue(visit({ status: 'declined', reason: 'Out of bread.' }));
    await pass(20_000);
    expect(screen.getByText('We cannot take your order')).toBeTruthy();
    expect(screen.getByText('Out of bread.')).toBeTruthy();
    const looks = api.fetchOrderVisit.mock.calls.length;
    await pass(60_000);
    expect(api.fetchOrderVisit).toHaveBeenCalledTimes(looks);
  });

  it('is cancelled by the guest after a second thought', async () => {
    api.cancelOrderVisit.mockResolvedValue(visit({ status: 'cancelled' }));
    open('/erp/order/status#secret-token');
    fireEvent.click(await screen.findByRole('button', { name: 'Cancel the order' }));
    expect(api.cancelOrderVisit).not.toHaveBeenCalled();
    const dialog = await screen.findByRole('alertdialog');
    fireEvent.click(within(dialog).getByRole('button', { name: 'Cancel the order' }));
    await screen.findByText('You cancelled this order');
    expect(api.cancelOrderVisit).toHaveBeenCalledWith('secret-token');
  });

  it('does not say the guest cancelled an order that was closed for them', async () => {
    api.fetchOrderVisit.mockResolvedValue(
      visit({ status: 'cancelled', reason: 'Nobody finished this order.' }),
    );
    open('/erp/order/status#secret-token');
    await screen.findByText('This order was closed');
    expect(screen.getByText('Nobody finished this order.')).toBeTruthy();
  });

  it('keeps what it read last through a lost connection', async () => {
    vi.useFakeTimers();
    const pass = (ms: number) => act(async () => vi.advanceTimersByTimeAsync(ms + 5));
    open('/erp/order/status#secret-token');
    await pass(0);
    api.fetchOrderVisit.mockRejectedValue(new TypeError('Failed to fetch'));
    await pass(20_000);
    expect(screen.getByText('We received your order')).toBeTruthy();
    expect(screen.getByText(/No connection right now/)).toBeTruthy();
  });
});

describe('the basket', () => {
  const [burger] = page.items;
  const line = (extra: Partial<QuoteLine> = {}): QuoteLine => ({
    product_id: 'burger',
    variant_id: '',
    quantity: 1,
    option_ids: ['large'],
    note: '',
    ...extra,
  });

  it('prices a dish with its options and says what is missing', () => {
    if (!burger) throw new Error('no burger');
    expect(unitPrice(page, burger, { variant_id: '', option_ids: ['large', 'cheese'] })).toBe(140);
    const problem = (...ids: string[]) =>
      choiceProblem(page, burger, { variant_id: '', option_ids: ids });
    expect(problem()).toBe('Choose at least 1 of Size.');
    expect(problem('large', 'cheese', 'bacon', 'egg')).toBe('Choose at most 2 of Extras.');
    expect(problem('large')).toBe('');
    const [size] = page.groups;
    if (!size) throw new Error('no size');
    expect(toggleOption(['regular', 'cheese'], size, 'large')).toEqual(['cheese', 'large']);
  });

  it('adds the same dish to its line, up to the most the server takes', () => {
    let lines = addLine([], line({ quantity: 30 }));
    lines = addLine(lines, line({ quantity: 30 }));
    expect(lines).toHaveLength(1);
    expect(lines[0]?.quantity).toBe(50);
    lines = addLine(lines, line({ note: 'No onions' }));
    expect(lines).toHaveLength(2);
    expect(setQuantity(lines, lines[0]?.key ?? '', 0)).toHaveLength(1);
  });

  it('drops lines the menu no longer has, and junk kept in the browser', () => {
    const lines = addLine(addLine([], line()), line({ option_ids: ['large', 'gone'] }));
    expect(onTheMenu(page, lines)).toHaveLength(1);
    expect(onTheMenu({ ...page, items: [] }, lines)).toHaveLength(0);
    sessionStorage.setItem('erp-order:x', '{"requestId":"short","lines":[]}');
    expect(readBasket('x')).toBeNull();
    sessionStorage.setItem('erp-order:x', 'not json');
    expect(readBasket('x')).toBeNull();
    const requestId = 'a'.repeat(48);
    sessionStorage.setItem(
      'erp-order:x',
      JSON.stringify({ requestId, lines: [{ product_id: 'burger', quantity: 1.5 }, null, line()] }),
    );
    expect(readBasket('x')).toMatchObject({ requestId, lines: [{ product_id: 'burger' }] });
  });
});
