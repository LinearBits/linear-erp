// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';

const mocks = vi.hoisted(() => ({
  call: vi.fn(),
  invalidate: vi.fn(),
  reload: vi.fn(),
  quote: undefined as unknown,
  quoteError: null as string | null,
  mayRenew: true,
  keys: [] as (string | null)[],
}));

vi.mock('@erp-platform/api/client', () => ({ callErpFunction: mocks.call }));
vi.mock('@erp/hooks/useErpSession', () => ({ useErpCan: () => () => mocks.mayRenew }));
vi.mock('@erp-platform/api/useErpResource', () => ({
  invalidateErpResources: mocks.invalidate,
  useErpResource: (key: string | null) => {
    mocks.keys.push(key);
    return {
      data: key?.startsWith('memberships:quote:') ? mocks.quote : undefined,
      error: key?.startsWith('memberships:quote:') ? mocks.quoteError : null,
      lastError: null,
      loading: false,
      reload: mocks.reload,
    };
  },
}));
vi.mock('@erp/components/RefPicker', () => ({
  RefPicker: ({
    label,
    value,
    onChange,
  }: {
    readonly label: string;
    readonly value: string;
    readonly onChange: (id: string) => void;
  }) => <input aria-label={label} value={value} onChange={(e) => onChange(e.target.value)} />,
}));

import { MembershipSaleSheet } from './MembershipSaleSheet';

const offer = {
  allowed: true,
  tier_name: 'Gold',
  months: 12,
  price: 120,
  currency: 'USD',
  starts_on: '2027-01-01',
  ends_on: '2027-12-31',
};
const sale = {
  member_id: 'm1',
  period_id: 'p1',
  starts_on: '2027-01-01',
  ends_on: '2027-12-31',
  price: 120,
  currency: 'USD',
  invoice_id: 'i1',
  invoice_number: 'INV-9',
  started: true,
};

afterEach(() => {
  cleanup();
  vi.clearAllMocks();
  mocks.quote = undefined;
  mocks.quoteError = null;
  mocks.mayRenew = true;
  mocks.keys = [];
});

const type = (label: string, value: string) =>
  fireEvent.change(screen.getByLabelText(new RegExp(`^${label}`)), { target: { value } });
const send = (name: RegExp) => fireEvent.click(screen.getByRole('button', { name }));

describe('MembershipSaleSheet', () => {
  it('blocks a stale quote after a failed refresh, including form submission by keyboard', () => {
    mocks.quote = offer;
    mocks.quoteError = 'The quote changed.';
    render(<MembershipSaleSheet memberId="m1" onClose={vi.fn()} />);
    expect(screen.getByRole('button', { name: 'Renew and invoice' })).toHaveProperty(
      'disabled',
      true,
    );
    fireEvent.submit(screen.getByLabelText('Tier').closest('form')!);
    expect(mocks.call).not.toHaveBeenCalled();
    expect(screen.getByText(/Could not load the price. The quote changed./)).toBeTruthy();
  });

  it('does not offer renewal when a new sale finds an existing member but editing is unavailable', () => {
    mocks.mayRenew = false;
    mocks.quote = { allowed: false, member_id: 'm7', reason: 'Already a member' };
    render(<MembershipSaleSheet customerId="c1" onClose={vi.fn()} />);
    type('Tier', 't1');
    expect(screen.queryByRole('button', { name: 'Renew it' })).toBeNull();
  });

  it('asks for the customer and the tier before anything is sent', () => {
    render(<MembershipSaleSheet onClose={vi.fn()} />);
    send(/^Sell and invoice/);
    expect(screen.getByText('Choose the customer.')).toBeTruthy();
    type('Customer', 'c1');
    send(/^Sell and invoice/);
    expect(screen.getByText('Choose the tier.')).toBeTruthy();
    expect(mocks.call).not.toHaveBeenCalled();
    expect(mocks.keys.every((key) => key === null)).toBe(true);
  });

  it('shows the price before tax and its dates, then sells on the day it showed', async () => {
    mocks.quote = offer;
    mocks.call.mockResolvedValue(sale);
    const onClose = vi.fn();
    render(<MembershipSaleSheet onClose={onClose} />);
    type('Customer', 'c1');
    type('Tier', 't1');
    expect(screen.getByText('Gold, 12 months: Jan 1, 2027 to Dec 31, 2027')).toBeTruthy();
    expect(screen.getByText('$120.00 before tax')).toBeTruthy();
    const write = vi.spyOn(navigator.clipboard, 'writeText').mockResolvedValue(undefined);
    try {
      fireEvent.click(screen.getByRole('button', { name: 'Copy quote' }));
      expect(write).toHaveBeenCalledWith(
        'Gold, 12 months: Jan 1, 2027 to Dec 31, 2027\n$120.00 before tax',
      );
    } finally {
      write.mockRestore();
    }
    send(/^Sell and invoice/);
    await waitFor(() => expect(onClose).toHaveBeenCalled());
    expect(mocks.call).toHaveBeenCalledWith('sellMembership', {
      customer_id: 'c1',
      membership_tier_id: 't1',
      member_number: '',
      starts_on: '2027-01-01',
      idempotency_key: expect.any(String),
    });
    expect(mocks.invalidate).toHaveBeenCalledWith('entity:Member:');
  });

  it('sends a retry after a dropped answer under the same key', async () => {
    mocks.quote = offer;
    mocks.call.mockRejectedValueOnce(new Error('The network dropped.')).mockResolvedValue(sale);
    const onClose = vi.fn();
    render(<MembershipSaleSheet memberId="m1" onClose={onClose} />);
    send(/^Renew and invoice/);
    expect(await screen.findByText('The network dropped.')).toBeTruthy();
    send(/^Renew and invoice/);
    await waitFor(() => expect(onClose).toHaveBeenCalled());
    const [first, second] = mocks.call.mock.calls;
    expect(first?.[0]).toBe('renewMembership');
    expect(second?.[1].idempotency_key).toBe(first?.[1].idempotency_key);
  });

  it('offers to renew when the customer already has a membership', () => {
    mocks.quote = {
      allowed: false,
      reason: 'This customer already has a membership. Renew that one instead.',
      member_id: 'm7',
      price: 0,
      currency: 'USD',
    };
    render(<MembershipSaleSheet customerId="c1" onClose={vi.fn()} />);
    type('Tier', 't1');
    expect(
      (screen.getByRole('button', { name: /^Sell and invoice/ }) as HTMLButtonElement).disabled,
    ).toBe(true);
    send(/^Renew it/);
    expect(screen.getByRole('heading', { name: 'Renew membership' })).toBeTruthy();
    expect(mocks.keys).toContain('memberships:quote:m7:c1:');
    expect(mocks.keys).toContain('memberships:periods:m7');
  });

  it('marks the sale form inert while submitting', () => {
    let resolveCall: () => void = () => {};
    mocks.quote = offer;
    mocks.call.mockReturnValueOnce(
      new Promise((resolve) => {
        resolveCall = () => resolve(sale);
      }),
    );
    render(<MembershipSaleSheet memberId="m1" onClose={vi.fn()} />);
    const form = document.querySelector('form') as HTMLFormElement;
    expect(form.inert).toBe(false);
    send(/^Renew and invoice/);
    expect(form.inert).toBe(true);
    resolveCall();
  });
});
