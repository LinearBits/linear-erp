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

it('is absent on records nobody is emailed about', () => {
  const { container } = show('Invoice');
  expect(container.textContent).toBe('');
  expect(state.keys).toEqual([null]);
});
