// @vitest-environment happy-dom
import { cleanup, render, screen } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, expect, it, vi } from 'vitest';
import { CustomerMessages } from './CustomerMessages';

const state = vi.hoisted(() => ({ data: undefined as unknown, keys: [] as (string | null)[] }));
vi.mock('@erp-platform/api/client', () => ({ callErpFunction: vi.fn() }));
vi.mock('@erp-platform/api/useErpResource', () => ({
  useErpResource: (key: string | null) => {
    state.keys.push(key);
    return { data: key ? state.data : undefined, loading: false, error: null, reload: vi.fn() };
  },
}));
vi.mock('@erp/hooks/useErpSession', () => ({ useErpCan: () => () => true }));

const show = (entity = 'Appointment') =>
  render(
    <MemoryRouter>
      <CustomerMessages entity={entity} id="a1" />
    </MemoryRouter>,
  );

afterEach(() => {
  cleanup();
  state.keys = [];
});

it('lists what was sent, what waits and what failed', () => {
  state.data = {
    on: true,
    to: 'mona@example.com',
    messages: [
      {
        kind: 'appointment_reminder',
        to: 'mona@example.com',
        status: 'queued',
        send_at: new Date(Date.now() + 86_400_000).toISOString(),
      },
      {
        kind: 'appointment_confirmation',
        to: 'mona@example.com',
        status: 'failed',
        send_at: '2026-12-01T10:00:00Z',
        error: 'The mailbox does not exist.',
      },
    ],
  };
  show();
  expect(screen.getByText('Reminder')).toBeTruthy();
  expect(screen.getByText('Goes out')).toBeTruthy();
  expect(screen.getByText('Not delivered')).toBeTruthy();
  expect(screen.getByText('The mailbox does not exist.')).toBeTruthy();
});

it('says why nothing was sent', () => {
  state.data = { on: false, to: '', messages: [] };
  show();
  expect(screen.getByText(/Customers are not emailed/)).toBeTruthy();
  expect(screen.getByRole('link', { name: 'Bookings settings' }).getAttribute('href')).toBe(
    '/erp/settings/configure/bookings',
  );
  cleanup();
  state.data = { on: true, to: '', messages: [] };
  show();
  expect(screen.getByText(/Add an email address/)).toBeTruthy();
});

it('lists the texts with what became of each, and why one did not go', () => {
  state.data = {
    on: false,
    to: '',
    messages: [],
    texts_on: true,
    text_to: '+201001234567',
    texts: [
      {
        kind: 'appointment_confirmation',
        to: '+201001234567',
        status: 'sent',
        send_at: '2026-12-01T10:00:00Z',
        sent_at: '2026-12-01T10:00:05Z',
      },
      {
        kind: 'appointment_change',
        to: '+201001234567',
        status: 'failed',
        send_at: '2026-12-02T10:00:00Z',
        error: 'This number asked for no more texts.',
      },
    ],
  };
  show();
  const list = screen.getByRole('list', { name: 'Text messages to the customer' });
  expect(list.textContent).toContain('Confirmation');
  expect(list.textContent).toContain('Sent');
  expect(list.textContent).toContain('+201001234567');
  expect(screen.getByText('This number asked for no more texts.')).toBeTruthy();
});

it('says what a text needs, and keeps quiet where the company sends none', () => {
  state.data = { on: true, to: 'mona@example.com', messages: [], texts_on: true, text_to: '' };
  show();
  expect(screen.getByText(/Add a phone number to text the customer/)).toBeTruthy();
  cleanup();
  state.data = { on: true, to: 'mona@example.com', messages: [], texts_on: false, text_to: '' };
  show();
  expect(screen.queryByText('Text messages to the customer')).toBeNull();
});

it('is absent on records nobody is emailed about', () => {
  const { container } = show('Invoice');
  expect(container.textContent).toBe('');
  expect(state.keys).toEqual([null]);
});
