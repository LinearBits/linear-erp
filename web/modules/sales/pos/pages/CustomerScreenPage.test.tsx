/**
 * @vitest-environment happy-dom
 */
import { act, cleanup, fireEvent, render, screen } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { DISPLAY_STALE_MS, displayChannelName, type DisplayState } from '../lib/customerDisplay';
import { useDisplayPublisher, type DisplayDraft } from '../lib/useDisplayChannel';
import CustomerScreenPage from './CustomerScreenPage';

/** One browser's channels: a message reaches every other channel of the name. */
class Channel {
  static open: Channel[] = [];
  onmessage: ((event: MessageEvent) => void) | null = null;
  constructor(readonly name: string) {
    Channel.open.push(this);
  }
  postMessage(data: unknown) {
    for (const other of Channel.open)
      if (other !== this && other.name === this.name)
        other.onmessage?.({ data: structuredClone(data) } as MessageEvent);
  }
  close() {
    Channel.open = Channel.open.filter((c) => c !== this);
  }
}

const cart: DisplayState = {
  registerId: 'reg-1',
  registerName: 'Front',
  shopName: 'Nile Corner Shop',
  offers: ['gift-cards'],
  cashierName: 'Karim',
  phase: 'cart',
  lines: [{ name: 'Bread loaf', quantity: 2, unitPrice: 25, amount: 50 }],
  subtotal: 50,
  tax: 6.14,
  total: 50,
  taxIncluded: true,
  currency: 'EGP',
  customerName: '',
  received: null,
  change: null,
  at: 1,
};

const show = (path: string) =>
  render(
    <MemoryRouter initialEntries={[path]}>
      <CustomerScreenPage />
    </MemoryRouter>,
  );

let till: Channel;
const post = (message: unknown) => act(() => till.postMessage(message));

beforeEach(() => {
  Channel.open = [];
  vi.stubGlobal('BroadcastChannel', Channel);
  till = new Channel(displayChannelName('reg-1'));
});
afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

describe('CustomerScreenPage', () => {
  it('drops an interrupted cart and reconnects without fetching customer data', () => {
    vi.useFakeTimers();
    try {
      show('/erp/pos/customer-screen?register=reg-1');
      post({ type: 'state', state: cart });
      expect(screen.getByText('Bread loaf')).toBeTruthy();
      act(() => vi.advanceTimersByTime(DISPLAY_STALE_MS));
      expect(screen.queryByText('Bread loaf')).toBeNull();
      expect(screen.getByText('Waiting for the till')).toBeTruthy();
      const hello = vi.fn();
      till.onmessage = hello;
      fireEvent.click(screen.getByRole('button', { name: 'Reconnect' }));
      expect(hello).toHaveBeenCalledWith({ data: { type: 'hello' } });
    } finally {
      vi.useRealTimers();
    }
  });

  it('keeps a newer cart when a previous till closes late', () => {
    show('/erp/pos/customer-screen?register=reg-1');
    post({ type: 'state', state: { ...cart, at: 10 } });
    post({ type: 'closed', registerId: 'reg-1', at: 9 });
    expect(screen.getByText('Bread loaf')).toBeTruthy();
    post({ type: 'closed', registerId: 'reg-1', at: 11 });
    expect(screen.queryByText('Bread loaf')).toBeNull();
  });

  it('closes the display when the till detaches its cart without unmounting', () => {
    function Publisher({ draft }: { readonly draft: DisplayDraft | null }) {
      useDisplayPublisher('reg-1', draft);
      return null;
    }
    show('/erp/pos/customer-screen?register=reg-1');
    const publisher = render(<Publisher draft={cart} />);
    expect(screen.getByText('Bread loaf')).toBeTruthy();
    publisher.rerender(<Publisher draft={null} />);
    expect(screen.queryByText('Bread loaf')).toBeNull();
    expect(screen.getByText('Waiting for the till')).toBeTruthy();
  });

  it('follows the till from an empty cart to the change, with no app around it', () => {
    show('/erp/pos/customer-screen?register=reg-1');
    expect(document.documentElement.dataset['posRegister']).toBe('shopper');
    expect(screen.getByRole('status').textContent).toBe('Waiting for the till');
    expect(screen.queryByRole('link')).toBeNull();

    post({ type: 'state', state: cart });
    expect(screen.getByText('Bread loaf')).toBeTruthy();
    expect(screen.getByText('Tax included')).toBeTruthy();
    expect(screen.getByText('Served by Karim')).toBeTruthy();

    post({ type: 'state', state: { ...cart, phase: 'paying' } });
    expect(screen.getByText('Ready for payment')).toBeTruthy();

    post({ type: 'state', state: { ...cart, phase: 'paid', received: 100, change: 50 } });
    expect(screen.getByText('Thank you!')).toBeTruthy();
    expect(screen.getByText(/Your change/)).toBeTruthy();
  });

  it('keeps the shop name on its welcome after the till closes', () => {
    show('/erp/pos/customer-screen?register=reg-1');
    post({ type: 'state', state: { ...cart, phase: 'idle', lines: [] } });
    post({ type: 'closed', registerId: 'reg-1', at: 2 });
    expect(screen.getByText('Nile Corner Shop')).toBeTruthy();
    expect(screen.getByText('Waiting for the till')).toBeTruthy();
  });

  it('says how to open it when no register is named', () => {
    show('/erp/pos/customer-screen');
    expect(screen.getByRole('alert').textContent).toContain('Open this screen from the till');
  });

  it('gives the window back when it goes away', () => {
    show('/erp/pos/customer-screen?register=reg-1').unmount();
    expect(document.documentElement.dataset['posRegister']).toBeUndefined();
  });
});
