/**
 * @vitest-environment happy-dom
 */
import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

const mocks = vi.hoisted(() => ({ scopes: undefined as unknown, error: null as string | null }));

vi.mock('@erp-platform/api/useErpResource', () => ({
  invalidateErpResources: vi.fn(),
  useErpResource: () => ({
    data: mocks.error ? undefined : mocks.scopes,
    loading: false,
    error: mocks.error,
    errorStatus: null,
    reload: vi.fn(),
  }),
}));
vi.mock('@erp-platform/api/client', () => ({ erpRequest: vi.fn(), callErpFunction: vi.fn() }));

import { erpRequest } from '@erp-platform/api/client';
import { scopeLabels, type KeyArea } from '../lib/apiKeyAreas';
import { CreateKeyForm } from './CreateKeyForm';

const area = (resource: string, group: string, more: Partial<KeyArea> = {}): KeyArea => ({
  resource,
  group,
  read: { scope: `read:${resource}` },
  creates: false,
  edits: false,
  ...more,
});

const renderForm = () => {
  const onCreated = vi.fn();
  const onDirtyChange = vi.fn();
  render(
    <CreateKeyForm
      formId="f"
      companyId="c-1"
      onCreated={onCreated}
      onBusy={vi.fn()}
      onDirtyChange={onDirtyChange}
    />,
  );
  return { onCreated, onDirtyChange };
};

beforeEach(() => {
  mocks.error = null;
  mocks.scopes = {
    requests_a_minute: 300,
    areas: [
      area('vendor', 'Buying', { write: { scope: 'write:vendor' }, creates: true, edits: true }),
      area('journalentry', 'Money'),
      area('quotation', 'Selling', {
        write: { scope: 'write:quotation', refused: 'you do not hold quotation:create' },
        creates: true,
      }),
      area('expense', 'Money', { read: { scope: 'read:expense', refused: 'only some' } }),
    ],
  };
  vi.mocked(erpRequest).mockReset();
  vi.mocked(erpRequest).mockResolvedValue({ data: { id: 'k-1', name: 'Orders', key: 'lb_x' } });
});
afterEach(cleanup);

const pick = () =>
  screen.getByRole<HTMLSelectElement>('combobox', { name: 'Add one kind of record' });
const submit = () =>
  fireEvent.submit(screen.getByRole('textbox', { name: 'Name' }).closest('form')!);
const sent = () => (vi.mocked(erpRequest).mock.calls[0]?.[1] as { body: unknown }).body;

describe('CreateKeyForm', () => {
  it('gives a key single kinds of record, within what its creator may give', async () => {
    const { onCreated, onDirtyChange } = renderForm();
    expect([...pick().options].map((o) => o.text)).toEqual([
      'Choose a kind of record',
      'Suppliers',
      'Journal entries',
      'Quotations',
    ]);
    expect(screen.getByText(/1 kind not offered/)).toBeTruthy();
    fireEvent.change(screen.getByRole('textbox', { name: 'Name' }), {
      target: { value: 'Orders' },
    });
    fireEvent.click(screen.getByRole('checkbox', { name: 'Read sales' }));
    submit();
    expect(screen.getByRole('alert').textContent).toContain('Choose at least one');

    for (const value of ['vendor', 'quotation', 'journalentry'])
      fireEvent.change(pick(), { target: { value } });
    const list = screen.getByRole('list', { name: 'Kinds of record this key is given' });
    // Only suppliers can be written: quotations are refused, entries have no write.
    expect(within(list).getAllByRole('combobox')).toHaveLength(1);
    fireEvent.change(
      within(list).getByRole('combobox', { name: 'What the key may do with Suppliers' }),
      { target: { value: 'write' } },
    );
    fireEvent.click(within(list).getByRole('button', { name: 'Remove Journal entries' }));
    expect(onDirtyChange).toHaveBeenLastCalledWith(true);
    fireEvent.change(screen.getByRole('textbox', { name: /Requests a minute/ }), {
      target: { value: '60' },
    });
    submit();
    await waitFor(() => expect(onCreated).toHaveBeenCalledWith('Orders', 'lb_x'));
    expect(sent()).toEqual({
      name: 'Orders',
      scopes: ['read:vendor', 'write:vendor', 'read:quotation'],
      rate_limit_per_min: 60,
    });
  });

  it('says so when the limit is more than the server allows', () => {
    renderForm();
    fireEvent.change(screen.getByRole('textbox', { name: 'Name' }), {
      target: { value: 'Orders' },
    });
    const limit = screen.getByRole('textbox', { name: /Requests a minute/ });
    for (const [value, says] of [
      ['301', 'The server allows one key 300 a minute.'],
      ['1.5', 'Enter a whole number'],
      ['0', 'Enter a whole number'],
    ] as const) {
      fireEvent.change(limit, { target: { value } });
      submit();
      expect(limit.getAttribute('aria-invalid')).toBe('true');
      expect(screen.getByText(new RegExp(says))).toBeTruthy();
    }
    expect(erpRequest).not.toHaveBeenCalled();
  });

  it('still makes a key when the kinds of record could not load', async () => {
    mocks.error = 'down';
    const { onCreated } = renderForm();
    expect(screen.getByRole('status').textContent).toContain('The choices above still work');
    fireEvent.change(screen.getByRole('textbox', { name: 'Name' }), {
      target: { value: 'Orders' },
    });
    submit();
    await waitFor(() => expect(onCreated).toHaveBeenCalled());
    expect(sent()).toEqual({ name: 'Orders', scopes: ['read:sales'] });
  });
});

it('names what a key may do, reading and writing as one', () => {
  expect(
    scopeLabels(['write:vendor', 'read:sales', 'read:vendor', 'read:rfq', 'write:coupon']),
  ).toEqual([
    'Read sales',
    'Read and write suppliers',
    'Read requests for quotation',
    'Write coupons',
  ]);
});
