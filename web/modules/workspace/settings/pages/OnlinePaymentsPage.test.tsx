// @vitest-environment happy-dom
import { act, cleanup, fireEvent, render, screen, within } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { callErpFunction } from '@erp-platform/api/client';
import { resetErpResourcesForTests } from '@erp-platform/api/useErpResource';
import OnlinePaymentsPage from './OnlinePaymentsPage';

const state = vi.hoisted(() => ({
  account: null as Record<string, unknown> | null,
  payments: [] as Record<string, unknown>[],
  may: new Set<string>(),
}));
vi.mock('@erp-platform/api/client', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@erp-platform/api/client')>()),
  callErpFunction: vi.fn(),
}));
vi.mock('@erp/hooks/useErpSession', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@erp/hooks/useErpSession')>()),
  useErpCan: () => (permission: string) => state.may.has(permission),
}));
const call = vi.mocked(callErpFunction);

const KEY = 'sk_test_' + '2'.repeat(20) + '0000';
const SECRET = 'whsec_' + 'A'.repeat(24);
const connected = {
  provider: 'stripe',
  provider_title: 'Stripe',
  key_hint: '0000',
  live: false,
  webhook_url: 'https://shop.example.com/api/v1/public/payment-webhooks/stripe/abc123',
  webhook_events: [
    'checkout.session.completed',
    'checkout.session.async_payment_succeeded',
    'checkout.session.async_payment_failed',
    'checkout.session.expired',
    'charge.refunded',
  ],
  webhook_secret_set: false,
  webhook_seen_at: null,
  pay_invoices: false,
  pay_orders: false,
  checked_at: '2026-12-20T10:00:00Z',
};

beforeEach(() => {
  state.account = null;
  state.payments = [];
  state.may = new Set(['payment:view', 'payment:edit', 'invoices:view']);
  call.mockImplementation(async (name: string, payload?: unknown) => {
    const sent = (payload ?? {}) as Record<string, unknown>;
    if (name === 'getOnlinePaymentAttempts') return { payments: state.payments };
    if (name === 'markOnlinePaymentReviewed') {
      state.payments = state.payments.filter((p) => p['id'] !== sent['id']);
      return { payment: null };
    }
    if (name === 'removeOnlinePayments') state.account = null;
    if (name === 'saveOnlinePayments') {
      state.account = { ...(state.account ?? connected) };
      if (sent['webhook_secret']) state.account['webhook_secret_set'] = true;
      if ('pay_invoices' in sent) state.account['pay_invoices'] = sent['pay_invoices'];
      if ('pay_orders' in sent) state.account['pay_orders'] = sent['pay_orders'];
    }
    return { account: state.account };
  });
});
afterEach(() => {
  cleanup();
  resetErpResourcesForTests();
  vi.clearAllMocks();
});

const show = async () => {
  render(
    <MemoryRouter>
      <OnlinePaymentsPage />
    </MemoryRouter>,
  );
  await screen.findByText('What is used now');
};
const type = (label: string, value: string) =>
  fireEvent.change(screen.getByLabelText(label), { target: { value } });
const press = (name: string) =>
  act(async () => fireEvent.click(screen.getByRole('button', { name })));
const saved = () => call.mock.calls.filter(([name]) => name === 'saveOnlinePayments');

describe('Online payments', () => {
  it('previews the account mode and requires confirmation before switching to live payments', async () => {
    state.account = { ...connected, webhook_secret_set: true };
    await show();
    expect(screen.getByRole('button', { name: 'Copy webhook events' })).toBeTruthy();
    const liveKey = KEY.replace('sk_test_', 'sk_live_');
    type('Secret key', liveKey);
    expect(screen.getByText('Live, for real payments')).toBeTruthy();
    await press('Check and replace the key');
    expect(saved()).toHaveLength(0);
    expect(screen.getByRole('heading', { name: 'Switch to Stripe live payments?' })).toBeTruthy();
    await press('Switch account');
    expect(call).toHaveBeenCalledWith('saveOnlinePayments', { secret_key: liveKey });
  });

  it('clears a key when changing providers so the old key cannot be sent to a different provider', async () => {
    await show();
    type('Secret key', KEY);
    type('Payment provider', 'revolut');
    expect(screen.getByLabelText('Secret key')).toHaveProperty('value', '');
    await press('Check and connect');
    expect(saved()).toHaveLength(0);
  });

  it('keeps what is typed in one field when another is saved', async () => {
    state.account = { ...connected, webhook_secret_set: true };
    await show();
    const value = (label: string) => (screen.getByLabelText(label) as HTMLInputElement).value;
    type('Signing secret', SECRET);
    type('Secret key', KEY);
    await act(async () =>
      fireEvent.click(screen.getByRole('switch', { name: /Let customers pay invoices online/ })),
    );
    expect([value('Secret key'), value('Signing secret')]).toEqual([KEY, SECRET]);
    await press('Check and replace the key');
    expect([value('Secret key'), value('Signing secret')]).toEqual(['', SECRET]);
    type('Secret key', KEY);
    await press('Save the signing secret');
    expect([value('Secret key'), value('Signing secret')]).toEqual([KEY, '']);
  });

  it('connects an account in three steps and never shows the key again', async () => {
    await show();
    expect(screen.getByText(/this system never holds your money/)).toBeTruthy();
    expect(screen.queryByText(/^Step 2/)).toBeNull();
    await press('Check and connect');
    expect(screen.getByText('Paste your secret key.')).toBeTruthy();
    type('Secret key', 'pk_test_' + '1'.repeat(20) + '0000');
    await press('Check and connect');
    expect(screen.getByText(/^This is the publishable key\./)).toBeTruthy();
    expect(saved()).toHaveLength(0);

    type('Secret key', ` ${KEY} `);
    await press('Check and connect');
    expect(call).toHaveBeenCalledWith('saveOnlinePayments', { secret_key: KEY });
    expect(await screen.findByText('Test mode')).toBeTruthy();
    expect((screen.getByLabelText('Secret key') as HTMLInputElement).value).toBe('');
    expect(document.body.textContent).not.toContain(KEY);
    expect(screen.getByText(/^This is a test key: no real money moves\./)).toBeTruthy();

    // Step 2: the address and the events to give Stripe, then its signing secret.
    expect(screen.getByText(connected.webhook_url)).toBeTruthy();
    const events = within(screen.getByRole('list', { name: 'Events to send' }));
    expect(events.getAllByRole('listitem').map((item) => item.textContent)).toEqual(
      connected.webhook_events,
    );
    const toggle = screen.getByRole('switch', { name: /Let customers pay invoices online/ });
    expect((toggle as HTMLButtonElement).disabled).toBe(true);
    expect(screen.getAllByText('Finish step 2 first.')).toHaveLength(2);
    type('Signing secret', KEY);
    await press('Save the signing secret');
    expect(screen.getByText(/^A signing secret starts with whsec_/)).toBeTruthy();
    type('Signing secret', SECRET);
    await press('Save the signing secret');
    expect(call).toHaveBeenCalledWith('saveOnlinePayments', { webhook_secret: SECRET });
    expect(await screen.findByText('Saved. Leave empty to keep it.')).toBeTruthy();

    // Step 3.
    await act(async () =>
      fireEvent.click(screen.getByRole('switch', { name: /Let customers pay invoices online/ })),
    );
    expect(call).toHaveBeenCalledWith('saveOnlinePayments', { pay_invoices: true });
    expect(await screen.findByText(/Customers can pay invoices online\./)).toBeTruthy();
  });

  it('says that a key of another account needs its own signing secret', async () => {
    state.account = { ...connected, webhook_secret_set: true, pay_invoices: true };
    await show();
    type('Secret key', KEY);
    await press('Check and replace the key');
    expect(screen.queryByText(/The old signing secret was removed/)).toBeNull();

    call.mockImplementationOnce(async () => {
      state.account = { ...connected };
      return { account: state.account };
    });
    type('Secret key', KEY);
    await press('Check and replace the key');
    expect(screen.getByRole('status', { name: 'Signing secret needed' }).textContent).toContain(
      'The old signing secret was removed',
    );
    type('Signing secret', SECRET);
    await press('Save the signing secret');
    expect(screen.queryByText(/The old signing secret was removed/)).toBeNull();
  });

  it('lets guests pay online orders with a switch of its own, off until asked', async () => {
    state.account = { ...connected };
    await show();
    const locked = screen.getByRole('switch', { name: /Let guests pay online orders on the page/ });
    expect((locked as HTMLButtonElement).disabled).toBe(true);
    expect(locked.getAttribute('aria-checked')).toBe('false');
    cleanup();
    resetErpResourcesForTests();

    state.account = { ...connected, webhook_secret_set: true };
    await show();
    expect(screen.getByText(/Customers cannot pay online yet\./)).toBeTruthy();
    await act(async () =>
      fireEvent.click(
        screen.getByRole('switch', { name: /Let guests pay online orders on the page/ }),
      ),
    );
    expect(call).toHaveBeenCalledWith('saveOnlinePayments', { pay_orders: true });
    expect(await screen.findByText(/Guests can pay online orders on the page\./)).toBeTruthy();
    expect(saved().some(([, sent]) => 'pay_invoices' in (sent as object))).toBe(false);
  });

  it('keeps what was typed when the provider refuses the key', async () => {
    await show();
    type('Secret key', KEY);
    call.mockRejectedValueOnce(new Error('Stripe does not know this key.'));
    await press('Check and connect');
    expect(screen.getByText('Stripe does not know this key.')).toBeTruthy();
    expect((screen.getByLabelText('Secret key') as HTMLInputElement).value).toBe(KEY);
    expect(screen.queryByText(/^Step 2/)).toBeNull();
  });

  it('lists the payments somebody has to look at', async () => {
    state.account = { ...connected, live: true, webhook_secret_set: true, pay_invoices: true };
    state.payments = [
      {
        id: 'a1',
        reference_id: 'inv-1',
        amount: '114',
        currency: 'EGP',
        status: 'needs_review',
        paid_at: '2026-12-20T10:00:00Z',
        refunded: '0',
        review_reason: 'not_recorded',
        review_note: 'Stripe took EGP 114.00 and it is not in your books.',
        created_at: '2026-12-20T09:55:00Z',
        provider_url: 'https://dashboard.stripe.com/payments/pi_FakePayment0001',
      },
    ];
    await show();
    expect(screen.getByText('Live')).toBeTruthy();
    const list = within(await screen.findByRole('list', { name: 'Online payments' }));
    expect(list.getByText('Not in the books')).toBeTruthy();
    expect(list.getByText(/it is not in your books/)).toBeTruthy();
    expect(list.getByRole('link', { name: 'Open the invoice' }).getAttribute('href')).toContain(
      'id=inv-1',
    );
    const outside = list.getByRole('link', { name: 'See it at the payment service' });
    expect(outside.getAttribute('rel')).toBe('noopener noreferrer');
    expect(call).toHaveBeenCalledWith(
      'getOnlinePaymentAttempts',
      { needs_review: true },
      expect.anything(),
    );
    await act(async () => fireEvent.click(list.getByRole('button', { name: 'Mark as checked' })));
    expect(call).toHaveBeenCalledWith('markOnlinePaymentReviewed', { id: 'a1' });
    expect(await screen.findByText('Nothing to check.')).toBeTruthy();
  });

  it('shows no payments to who may not see payments', async () => {
    state.account = { ...connected, webhook_secret_set: true };
    state.may = new Set();
    await show();
    expect(screen.queryByText('Payments to check')).toBeNull();
    expect(call).not.toHaveBeenCalledWith(
      'getOnlinePaymentAttempts',
      expect.anything(),
      expect.anything(),
    );
  });

  it('disconnects after asking', async () => {
    state.account = { ...connected, webhook_secret_set: true, pay_invoices: true };
    await show();
    await press('Disconnect');
    expect(screen.getByRole('heading', { name: 'Disconnect Stripe?' })).toBeTruthy();
    const buttons = screen.getAllByRole('button', { name: 'Disconnect' });
    await act(async () => fireEvent.click(buttons[buttons.length - 1]!));
    expect(call).toHaveBeenCalledWith('removeOnlinePayments', {});
    expect(await screen.findByText(/this system never holds your money/)).toBeTruthy();
  });

  it('connects Revolut as a second card payment provider', async () => {
    const REV_KEY = 'sk_sandbox_' + '9'.repeat(20) + '4321';
    const REV_SECRET = 'wsk_' + 'R'.repeat(24);
    const revolutConnected = {
      ...connected,
      provider: 'revolut',
      provider_title: 'Revolut',
      key_hint: '4321',
      webhook_url: 'https://shop.example.com/api/v1/public/payment-webhooks/revolut/abc123',
      webhook_events: ['ORDER_COMPLETED', 'ORDER_AUTHORISED', 'ORDER_CANCELLED', 'ORDER_FAILED'],
    };
    call.mockImplementation(async (name: string, payload?: unknown) => {
      const sent = (payload ?? {}) as Record<string, unknown>;
      if (name === 'getOnlinePaymentAttempts') return { payments: [] };
      if (name === 'getOnlineRefundJobs') return { jobs: [] };
      if (name === 'saveOnlinePayments') {
        state.account = { ...(state.account ?? revolutConnected) };
        if (sent['webhook_secret']) state.account['webhook_secret_set'] = true;
      }
      return {
        account: state.account,
        providers: [
          { name: 'stripe', title: 'Stripe', webhook_events: connected.webhook_events },
          { name: 'revolut', title: 'Revolut', webhook_events: revolutConnected.webhook_events },
        ],
      };
    });

    await show();
    fireEvent.change(screen.getByLabelText('Payment provider'), { target: { value: 'revolut' } });
    expect(screen.getByText('Step 1: Your Revolut key')).toBeTruthy();

    // Stripe key is rejected when Revolut is selected.
    type('Secret key', KEY);
    await press('Check and connect');
    expect(screen.getByText(/^This looks like a Stripe key\./)).toBeTruthy();

    // A key that does not say its account needs an answer first.
    const PLAIN_KEY = 'sk_' + 'Ab1-'.repeat(12) + '4321';
    type('Secret key', PLAIN_KEY);
    await press('Check and connect');
    expect(screen.getByText('Choose sandbox or live.')).toBeTruthy();
    expect(call).not.toHaveBeenCalledWith('saveOnlinePayments', expect.anything());
    fireEvent.change(screen.getByLabelText('Account of this key'), { target: { value: 'live' } });
    await press('Check and connect');
    expect(call).toHaveBeenCalledWith('saveOnlinePayments', {
      provider: 'revolut',
      secret_key: PLAIN_KEY,
      live: true,
    });
    state.account = null;
    cleanup();
    resetErpResourcesForTests();
    call.mockClear();
    await show();
    fireEvent.change(screen.getByLabelText('Payment provider'), { target: { value: 'revolut' } });

    type('Secret key', REV_KEY);
    await press('Check and connect');
    expect(call).toHaveBeenCalledWith('saveOnlinePayments', {
      provider: 'revolut',
      secret_key: REV_KEY,
    });
    expect(await screen.findByText(revolutConnected.webhook_url)).toBeTruthy();

    type('Signing secret', SECRET);
    await press('Save the signing secret');
    expect(screen.getByText(/^A Revolut signing secret starts with wsk_/)).toBeTruthy();

    type('Signing secret', REV_SECRET);
    await press('Save the signing secret');
    expect(call).toHaveBeenCalledWith('saveOnlinePayments', { webhook_secret: REV_SECRET });
  });
});
