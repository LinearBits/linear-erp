// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';

const mocks = vi.hoisted(() => ({
  answer: undefined as unknown,
  error: null as string | null,
  denied: new Set<string>(),
  asked: [] as (string | null)[],
  call: vi.fn(async (_fn: string, _args: Record<string, unknown>): Promise<unknown> => ({})),
  invalidate: vi.fn(),
  save: vi.fn(),
  toast: vi.fn(),
}));

vi.mock('@erp-platform/api/useErpResource', () => ({
  invalidateErpResources: mocks.invalidate,
  useErpResource: (key: string | null) => {
    mocks.asked.push(key);
    return {
      data: key && !mocks.error ? mocks.answer : undefined,
      error: key ? mocks.error : null,
      loading: false,
      reload: () => undefined,
    };
  },
}));
vi.mock('@erp-platform/api/client', () => ({ callErpFunction: mocks.call }));
vi.mock('@erp-platform/api/attachments', () => ({ saveBlob: mocks.save }));
vi.mock('@linearbits/sdk/ui', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@linearbits/sdk/ui')>()),
  useToast: () => ({ push: mocks.toast }),
}));
vi.mock('@erp/hooks/useErpSession', () => ({
  useErpCan: () => (permission: string) => !mocks.denied.has(permission),
  useErpCompany: () => ({ id: 'c1', name: 'Nile' }),
}));

import { EInvoiceSection } from './EInvoiceSection';

const show = (answer: unknown, props: { type?: string; status?: string } = {}) => {
  mocks.answer = answer;
  return render(
    <MemoryRouter>
      <EInvoiceSection
        id="i1"
        type={props.type ?? 'sales'}
        status={props.status ?? 'sent'}
        customerId="cu 1"
      />
    </MemoryRouter>,
  );
};
/** The section's own buttons, without the one that folds it. */
const buttons = () =>
  screen
    .getAllByRole('button')
    .map((button) => button.textContent)
    .filter((label) => label !== 'Electronic invoice');
const none = { state: '', problems: [], can_make: true };
const ready = {
  state: 'ready',
  made_at: '2026-12-02T10:00:00Z',
  problems: [],
  can_make: true,
};

afterEach(() => {
  cleanup();
  vi.clearAllMocks();
  mocks.call.mockResolvedValue({});
  mocks.asked = [];
  mocks.error = null;
  mocks.denied.clear();
});

describe('EInvoiceSection', () => {
  it('asks nothing for a bill, a draft, a cancelled invoice or a role without invoices', () => {
    for (const props of [{ type: 'purchase' }, { status: 'draft' }, { status: 'cancelled' }]) {
      expect(show(none, props).container.textContent).toBe('');
    }
    mocks.denied.add('invoice:view');
    expect(show(none).container.textContent).toBe('');
    expect(mocks.asked.every((key) => key === null)).toBe(true);
  });

  it('makes one, and says it goes nowhere by itself', async () => {
    show(none);
    expect(screen.getByText(/it is not sent to a tax office/)).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Make electronic invoice' }));
    await waitFor(() =>
      expect(mocks.call).toHaveBeenCalledWith('makeEInvoice', { invoice_id: 'i1' }),
    );
    expect(mocks.invalidate).toHaveBeenCalledWith('fn:getEInvoice:i1');
  });

  it('lists what is missing with where to put it right, and offers no button', () => {
    show({
      ...none,
      can_make: false,
      problems: [
        { at: 'company', message: 'Your company has no country', blocks: true },
        { at: 'customer', message: 'The customer has no country', blocks: true },
        { at: 'product', message: 'The product has no classification code', blocks: false },
      ],
    });
    expect(screen.getByText('2 details missing or wrong')).toBeTruthy();
    expect(screen.getByText('The customer has no country')).toBeTruthy();
    expect(screen.queryByText('The product has no classification code')).toBeNull();
    expect(screen.getByRole('link', { name: 'Company details' }).getAttribute('href')).toBe(
      '/erp/settings/companies?record=c1',
    );
    expect(screen.getByRole('link', { name: 'Customer details' }).getAttribute('href')).toBe(
      '/erp/customers/directory?record=cu%201',
    );
    expect(buttons()).toEqual([]);
    cleanup();
    expect(mocks.invalidate, 'read again after the visit').toHaveBeenCalledWith(
      'fn:getEInvoice:i1',
    );
  });

  it('downloads the one that was made', async () => {
    mocks.call.mockResolvedValue({
      file_name: 'Invoice INV-1.xml',
      content_type: 'application/xml',
      content: btoa('<Invoice/>'),
    });
    show(ready);
    expect(screen.getByText('Ready')).toBeTruthy();
    expect(screen.queryByRole('button', { name: 'Make it again' })).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: 'Download XML' }));
    await waitFor(() => expect(mocks.save).toHaveBeenCalledOnce());
    const [blob, name] = mocks.save.mock.calls[0] as [Blob, string];
    expect([name, blob.type, await blob.text()]).toEqual([
      'Invoice INV-1.xml',
      'application/xml',
      '<Invoice/>',
    ]);
    expect(mocks.call).toHaveBeenCalledWith('getEInvoiceFile', { invoice_id: 'i1' });
  });

  it('makes it again when a detail changed or it was rejected, and tells why not', async () => {
    mocks.call.mockRejectedValue(new Error('The customer has no country.'));
    show({ ...ready, changed: true });
    fireEvent.click(screen.getByRole('button', { name: 'Make it again' }));
    expect(await screen.findByText('The customer has no country.')).toBeTruthy();
    expect(mocks.call).toHaveBeenCalledWith('makeEInvoice', { invoice_id: 'i1', again: true });
    cleanup();
    show({ ...ready, state: 'rejected', reference: 'R-1', messages: ['The number is taken.'] });
    expect(screen.getByText('Rejected')).toBeTruthy();
    expect(screen.getByText('Reference R-1')).toBeTruthy();
    expect(screen.getByText('The number is taken.')).toBeTruthy();
    expect(screen.getByRole('button', { name: 'Make it again' })).toBeTruthy();
    cleanup();
    show({ ...ready, state: 'accepted', can_make: false });
    expect(buttons()).toEqual(['Download XML']);
  });

  it('gives the reason in place of the file when the role hides a detail', () => {
    show({ ...ready, can_make: false, reason: 'Your role does not show everything.' });
    expect(screen.getByText('Your role does not show everything.')).toBeTruthy();
    expect(buttons()).toEqual([]);
  });

  it('says when it could not be read', () => {
    mocks.error = 'Offline';
    show(none);
    expect(screen.getByText('Could not read the electronic invoice.')).toBeTruthy();
  });
});
