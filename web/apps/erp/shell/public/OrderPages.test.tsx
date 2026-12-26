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
  payOrderVisit: vi.fn(),
  fetchOrderPaid: vi.fn(),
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

const STRIPE = 'https://checkout.stripe.com/c/pay/cs_test_1';
const leave = () => vi.spyOn(window.location, 'assign').mockImplementation(() => undefined);
const awaiting = (extra: Partial<NonNullable<OrderVisit['pay']>> = {}): OrderVisit['pay'] => ({
  state: 'awaiting',
  amount: 130,
  until: later,
  can_pay: true,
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
  vi.restoreAllMocks();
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

  it('takes an email address only where the restaurant writes to its guests', async () => {
    open('/erp/order/abcdefghijkl');
    await orderBurger();
    expect(screen.queryByLabelText(/^Email/)).toBeNull();
    expect(screen.getByText('We call you if there is a question about your order.')).toBeTruthy();
  });

  it('sends the email address a guest leaves', async () => {
    api.fetchOrderPage.mockResolvedValue({ ...page, emails: true, texts: true });
    api.sendOrder.mockResolvedValue(visit({ token: 't' }));
    open('/erp/order/mnopqrstuvwx');
    await orderBurger();
    expect(screen.getByText(/^We text you when your order is accepted/)).toBeTruthy();
    const email = screen.getByLabelText(/^Email/);
    expect(email).toHaveProperty('required', false);
    expect(email).toHaveProperty('type', 'email');
    type(/^Name/, 'Nour');
    type(/^Phone/, '0100');
    type(/^Email/, ' nour@example.com ');
    fireEvent.click(await screen.findByRole('button', { name: 'Send the order · $130.00' }));
    await waitFor(() => expect(api.sendOrder).toHaveBeenCalled());
    expect(api.sendOrder.mock.calls[0]?.[1]).toMatchObject({ email: 'nour@example.com' });
  });

  it('sends no email address when the guest leaves none', async () => {
    api.fetchOrderPage.mockResolvedValue({ ...page, emails: true });
    api.sendOrder.mockResolvedValue(visit({ token: 't' }));
    open('/erp/order/yzabcdefghij');
    await orderBurger();
    type(/^Name/, 'Nour');
    type(/^Phone/, '0100');
    fireEvent.click(await screen.findByRole('button', { name: 'Send the order · $130.00' }));
    await waitFor(() => expect(api.sendOrder).toHaveBeenCalled());
    expect(api.sendOrder.mock.calls[0]?.[1]).not.toHaveProperty('email');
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

  it('sends a guest who must pay online to the payment page, by way of the order', async () => {
    const assign = leave();
    api.fetchOrderPage.mockResolvedValue({ ...page, payment: 'online' });
    api.sendOrder.mockResolvedValue(visit({ token: 'secret-token', pay: awaiting() }));
    api.fetchOrderVisit.mockResolvedValue(visit({ pay: awaiting() }));
    api.payOrderVisit.mockResolvedValue({ url: STRIPE });
    open('/erp/order/abcdefghijkl');
    await orderBurger();
    expect(screen.queryByRole('radiogroup', { name: 'How you pay' })).toBeNull();
    expect(screen.getByText(/^You pay by card on the next page\./)).toBeTruthy();
    expect(screen.queryByText('You pay when you collect.')).toBeNull();
    type(/^Name/, 'Nour');
    type(/^Phone/, '0100');
    fireEvent.click(await screen.findByRole('button', { name: 'Send and pay · $130.00' }));
    await waitFor(() => expect(assign).toHaveBeenCalledWith(STRIPE));
    expect(api.sendOrder.mock.calls[0]?.[1]).toMatchObject({ pay_online: true, total: 130 });
    expect(api.payOrderVisit).toHaveBeenCalledWith('secret-token');
    // The order's own page is what Back from the payment page lands on.
    await screen.findByText('Pay to send your order to the kitchen');
    expect(sessionStorage.getItem('erp:order-paying')).toBe('secret-token');
  });

  it('lets the guest choose how to pay where the restaurant offers both', async () => {
    const assign = leave();
    api.fetchOrderPage.mockResolvedValue({ ...page, payment: 'choice' });
    api.sendOrder.mockResolvedValue(visit({ token: 't' }));
    open('/erp/order/abcdefghijkl');
    await orderBurger();
    expect(screen.getByText('You pay when you collect.')).toBeTruthy();
    type(/^Name/, 'Nour');
    type(/^Phone/, '0100');
    fireEvent.click(await screen.findByRole('button', { name: 'Send the order · $130.00' }));
    await screen.findByText('We received your order');
    expect(api.sendOrder.mock.calls[0]?.[1]).not.toHaveProperty('pay_online');
    expect(api.payOrderVisit).not.toHaveBeenCalled();
    expect(assign).not.toHaveBeenCalled();
    cleanup();
    await closed();

    api.sendOrder.mockResolvedValue(visit({ token: 't2', pay: awaiting() }));
    api.fetchOrderVisit.mockResolvedValue(visit({ pay: awaiting() }));
    api.payOrderVisit.mockResolvedValue({ url: STRIPE });
    open('/erp/order/mnopqrstuvwx');
    await orderBurger();
    press('Now, by card');
    type(/^Name/, 'Nour');
    type(/^Phone/, '0100');
    fireEvent.click(await screen.findByRole('button', { name: 'Send and pay · $130.00' }));
    await waitFor(() => expect(assign).toHaveBeenCalledWith(STRIPE));
    expect(api.sendOrder.mock.calls[1]?.[1]).toMatchObject({ pay_online: true });
  });

  it('offers no payment on a page that takes none, and stays on the order when the payment page fails', async () => {
    const assign = leave();
    open('/erp/order/abcdefghijkl');
    await orderBurger();
    expect(screen.queryByRole('button', { name: 'Now, by card' })).toBeNull();
    cleanup();
    await closed();

    api.fetchOrderPage.mockResolvedValue({ ...page, payment: 'online' });
    api.sendOrder.mockResolvedValue(visit({ token: 'secret-token', pay: awaiting() }));
    api.fetchOrderVisit.mockResolvedValue(visit({ pay: awaiting() }));
    api.payOrderVisit.mockRejectedValue(new TypeError('Failed to fetch'));
    open('/erp/order/mnopqrstuvwx');
    await orderBurger();
    type(/^Name/, 'Nour');
    type(/^Phone/, '0100');
    fireEvent.click(await screen.findByRole('button', { name: 'Send and pay · $130.00' }));
    await screen.findByRole('button', { name: 'Pay $130.00 now' });
    expect(assign).not.toHaveBeenCalled();
    api.payOrderVisit.mockResolvedValue({ url: 'javascript:alert(1)' });
    press('Pay $130.00 now');
    await screen.findByText('The payment page could not be opened. Please try again.');
    expect(assign).not.toHaveBeenCalled();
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

  it('says how else the guest hears about the order', async () => {
    open('/erp/order/status#token-of-a-quiet-order');
    await screen.findByText(/no email or text message is sent/);
    cleanup();
    api.fetchOrderVisit.mockResolvedValue(visit({ emailed: true }));
    open('/erp/order/status#token-of-a-mailed-order');
    await screen.findByText(/We also email you when your order changes/);
    cleanup();
    api.fetchOrderVisit.mockResolvedValue(visit({ emailed: true, texted: true }));
    open('/erp/order/status#token-of-a-texted-order');
    await screen.findByText(/We also email and text you when your order changes/);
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

  it('says an order that must be paid online is not with the kitchen until it is paid', async () => {
    const assign = leave();
    api.fetchOrderVisit.mockResolvedValue(visit({ pay: awaiting() }));
    api.payOrderVisit.mockResolvedValue({ url: STRIPE });
    open('/erp/order/status#secret-token');
    await screen.findByText('Pay to send your order to the kitchen');
    expect(
      screen.getByText(
        /^We start on it once it is paid\. Pay by .+, or the order is called off\.$/,
      ),
    ).toBeTruthy();
    expect(screen.queryByText('We received your order')).toBeNull();
    expect(screen.queryByText(/^You pay (on delivery|when you collect)/)).toBeNull();
    press('Pay $130.00 now');
    await waitFor(() => expect(assign).toHaveBeenCalledWith(STRIPE));
    expect(api.payOrderVisit).toHaveBeenCalledWith('secret-token');
    expect(sessionStorage.getItem('erp:order-paying')).toBe('secret-token');
  });

  it('believes the server, not the address, when the guest comes back from paying', async () => {
    sessionStorage.setItem('erp:order-paying', 'secret-token');
    api.fetchOrderPaid.mockResolvedValue(visit({ pay: awaiting() }));
    open('/erp/order/status?pay=done');
    await screen.findByText(/^We have not heard that you paid yet\./);
    expect(api.fetchOrderPaid).toHaveBeenCalledWith('secret-token', expect.anything());
    expect(api.fetchOrderVisit).not.toHaveBeenCalled();
    expect(sessionStorage.getItem('erp:order-paying')).toBeNull();
    expect(screen.getByText('Pay to send your order to the kitchen')).toBeTruthy();

    api.fetchOrderPaid.mockResolvedValue(visit({ pay: { state: 'paid', amount: 130 } }));
    press('Check again');
    await screen.findByText('Paid online: $130.00.');
    expect(screen.getByText('We received your order')).toBeTruthy();
    expect(screen.queryByRole('button', { name: /^Pay / })).toBeNull();
    expect(screen.queryByText(/^You pay (on delivery|when you collect)/)).toBeNull();
    expect(api.fetchOrderPaid).toHaveBeenCalledTimes(2);
  });

  it('says so when the guest comes back without paying, or the tab forgot the order', async () => {
    sessionStorage.setItem('erp:order-paying', 'secret-token');
    api.fetchOrderPaid.mockResolvedValue(visit({ pay: awaiting() }));
    open('/erp/order/status?pay=back');
    await screen.findByText('You came back without paying. You can pay when you are ready.');
    cleanup();
    await closed();
    sessionStorage.clear();
    open('/erp/order/status?pay=done');
    await screen.findByText('Open your order link again');
    expect(api.fetchOrderPaid).toHaveBeenCalledTimes(1);
  });

  it('tells the truth about a payment that failed, is on its way or is being checked', async () => {
    api.fetchOrderVisit.mockResolvedValue(visit({ pay: awaiting({ last: 'failed' }) }));
    open('/erp/order/status#a');
    await screen.findByText(/^Your last payment did not go through\. No money was taken\./);
    expect(screen.getByRole('button', { name: 'Pay $130.00 now' })).toBeTruthy();
    cleanup();
    api.fetchOrderVisit.mockResolvedValue(visit({ pay: awaiting({ last: 'expired' }) }));
    open('/erp/order/status#b');
    await screen.findByText(/^The payment page you opened has closed\./);
    cleanup();
    api.fetchOrderVisit.mockResolvedValue(visit({ pay: awaiting({ can_pay: false }) }));
    open('/erp/order/status#c');
    await screen.findByText('Paying online is not possible right now. Please call the restaurant.');
    expect(screen.queryByRole('button', { name: /^Pay / })).toBeNull();
    cleanup();
    api.fetchOrderVisit.mockResolvedValue(visit({ pay: { state: 'processing', amount: 130 } }));
    open('/erp/order/status#d');
    await screen.findByText('Your payment is on its way');
    expect(screen.queryByRole('button', { name: /^Pay / })).toBeNull();
    expect(screen.getByRole('button', { name: 'Check again' })).toBeTruthy();
    cleanup();
    api.fetchOrderVisit.mockResolvedValue(visit({ pay: { state: 'checking', amount: 130 } }));
    open('/erp/order/status#e');
    await screen.findByText('We are checking your payment');
    expect(screen.getByText(/You do not need to pay again\./)).toBeTruthy();
    expect(screen.queryByRole('button', { name: /^Pay / })).toBeNull();
  });

  it('says the payment goes back when a paid order is called off, and follows it until it did', async () => {
    vi.useFakeTimers();
    const pass = (ms: number) => act(async () => vi.advanceTimersByTimeAsync(ms + 5));
    api.fetchOrderVisit.mockResolvedValue(visit({ pay: { state: 'paid', amount: 130 } }));
    api.cancelOrderVisit.mockResolvedValue(
      visit({ status: 'cancelled', pay: { state: 'returning', amount: 130, returning: 130 } }),
    );
    open('/erp/order/status#secret-token');
    await pass(0);
    fireEvent.click(screen.getByRole('button', { name: 'Cancel the order' }));
    await pass(0);
    const dialog = screen.getByRole('alertdialog');
    expect(within(dialog).getByText(/Your payment goes back to your card\./)).toBeTruthy();
    fireEvent.click(within(dialog).getByRole('button', { name: 'Cancel the order' }));
    await pass(0);
    expect(screen.getByText(/^\$130\.00 is going back to your card\./)).toBeTruthy();
    api.fetchOrderVisit.mockResolvedValue(
      visit({ status: 'cancelled', pay: { state: 'refunded', amount: 130, returned: 130 } }),
    );
    await pass(20_000);
    expect(screen.getByText(/^\$130\.00 went back to your card\./)).toBeTruthy();
    const looks = api.fetchOrderVisit.mock.calls.length;
    await pass(60_000);
    expect(api.fetchOrderVisit).toHaveBeenCalledTimes(looks);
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
