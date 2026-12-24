/** @vitest-environment happy-dom */
import { act, cleanup, fireEvent, render, screen, within } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';

const mocks = vi.hoisted(() => ({
  call: vi.fn(),
  data: undefined as unknown,
  error: null as string | null,
  can: true,
}));
vi.mock('@linearbits/sdk/ui', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@linearbits/sdk/ui')>()),
  useToast: () => ({ push: vi.fn() }),
}));
vi.mock('@erp-platform/api/useErpResource', () => ({
  invalidateErpResources: vi.fn(),
  useErpResource: () => ({
    data: mocks.data,
    error: mocks.error,
    errorStatus: null,
    loading: false,
    reload: vi.fn(),
    updatedAt: null,
  }),
}));
vi.mock('@erp-platform/api/client', () => ({ callErpFunction: mocks.call }));
vi.mock('@erp/hooks/useErpSession', () => ({ useErpCan: () => () => mocks.can }));

import { ContactsSection } from './ContactsSection';

const ana = {
  id: 'p1',
  name: 'Ana',
  role: 'Owner',
  email: 'ana@bakery.example',
  phone: '+20 100',
  gets_invoices: true,
};
const omar = { id: 'p2', name: 'Omar', role: '', email: '', phone: '', gets_invoices: false };

afterEach(() => {
  cleanup();
  vi.clearAllMocks();
  mocks.data = undefined;
  mocks.error = null;
  mocks.can = true;
});

const show = (record = {}) =>
  render(<ContactsSection customerId="c1" record={{ id: 'c1', ...record }} />);

describe('People to speak to', () => {
  it('names each person and who gets the invoices', () => {
    mocks.data = [ana, omar];
    show();
    const list = screen.getByRole('list', { name: 'People to speak to' });
    expect(within(list).getAllByRole('listitem')).toHaveLength(2);
    expect(within(list).getByText('Gets invoices')).toBeTruthy();
    expect(within(list).getByRole('link', { name: '+20 100' }).getAttribute('href')).toBe(
      'tel:+20100',
    );
    expect(screen.getByText(/payment reminders go to Ana\./)).toBeTruthy();
  });

  it('adds a person and asks for a name first', async () => {
    mocks.data = [];
    mocks.call.mockResolvedValue({ contacts: [] });
    show();
    fireEvent.click(screen.getByRole('button', { name: 'Add a person' }));
    fireEvent.click(screen.getByRole('button', { name: 'Save' }));
    expect(screen.getByText('Enter their name.')).toBeTruthy();
    expect(mocks.call).not.toHaveBeenCalled();
    fireEvent.change(screen.getByLabelText(/^Name/), { target: { value: ' Mona ' } });
    fireEvent.change(screen.getByLabelText('Email'), { target: { value: 'mona@bakery.example' } });
    fireEvent.click(
      screen.getByRole('switch', { name: 'Gets invoices, statements and payment reminders' }),
    );
    fireEvent.click(screen.getByRole('button', { name: 'Save' }));
    await act(async () => {});
    expect(mocks.call).toHaveBeenCalledWith('saveCustomerContact', {
      customer_id: 'c1',
      name: 'Mona',
      role: '',
      email: 'mona@bakery.example',
      phone: '',
      gets_invoices: true,
    });
  });

  it('keeps an edited person until discarding is confirmed', () => {
    mocks.data = [ana];
    show();
    const open = () => fireEvent.click(screen.getByRole('button', { name: 'Change Ana' }));
    const editor = () => within(screen.getByRole('dialog', { name: 'Change Ana' }));
    const cancel = () => fireEvent.click(editor().getByRole('button', { name: 'Cancel' }));
    open();
    cancel();
    expect(screen.queryByRole('dialog', { name: 'Change Ana' })).toBeNull();

    open();
    fireEvent.change(editor().getByLabelText('Phone'), { target: { value: '+20 200' } });
    cancel();
    const ask = () => within(screen.getByRole('alertdialog', { name: 'Discard changes?' }));
    fireEvent.click(ask().getByRole('button', { name: 'Keep editing' }));
    expect(editor().getByLabelText('Phone')).toHaveProperty('value', '+20 200');
    cancel();
    fireEvent.click(ask().getByRole('button', { name: 'Discard changes' }));
    expect(screen.queryByRole('dialog', { name: 'Change Ana' })).toBeNull();
    expect(mocks.call).not.toHaveBeenCalled();
  });

  it('removes a person after asking', async () => {
    mocks.data = [ana];
    mocks.call.mockResolvedValue({ contacts: [] });
    show();
    fireEvent.click(screen.getByRole('button', { name: 'Remove Ana' }));
    expect(screen.getByText(/they get no more invoices/)).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Remove' }));
    await act(async () => {});
    expect(mocks.call).toHaveBeenCalledWith('removeCustomerContact', {
      customer_id: 'c1',
      id: 'p1',
    });
  });

  it('is read only for a role that may not edit, and for an archived customer', () => {
    mocks.data = [ana];
    mocks.can = false;
    show();
    expect(screen.queryByRole('button', { name: 'Add a person' })).toBeNull();
    cleanup();
    mocks.can = true;
    show({ archived: true });
    expect(screen.queryByRole('button', { name: 'Change Ana' })).toBeNull();
  });

  it('says when the people could not be loaded', () => {
    mocks.error = 'offline';
    show();
    expect(screen.getByText('Could not load the people at this customer.')).toBeTruthy();
  });
});
