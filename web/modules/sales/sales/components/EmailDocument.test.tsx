/** @vitest-environment happy-dom */
import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { formatDateTime } from '@erp/kit/format';
import { DOCUMENT_SPECS } from '../lib/documents';
import { EmailDocumentButton, InvoiceEmailState, invoiceEmailText } from './EmailDocument';

const { invoke, push, read, reload, invalidate } = vi.hoisted(() => ({
  invoke: vi.fn(),
  push: vi.fn(),
  reload: vi.fn(),
  invalidate: vi.fn(),
  read: { data: undefined as unknown, error: null as string | null },
}));

vi.mock('@erp-platform/api/client', () => ({ callErpFunction: invoke }));
vi.mock('@erp-platform/api/useErpResource', () => ({
  invalidateErpResources: invalidate,
  useErpResource: () => ({ ...read, loading: false, reload }),
}));
vi.mock('@linearbits/sdk/ui', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@linearbits/sdk/ui')>()),
  useToast: () => ({ push }),
}));

afterEach(() => {
  cleanup();
  vi.clearAllMocks();
  read.data = undefined;
  read.error = null;
});

describe('EmailDocumentButton', () => {
  it('sends after a confirmation and re-reads where the email stands', async () => {
    invoke.mockResolvedValue({ to: 'ada@example.com' });
    render(<EmailDocumentButton spec={DOCUMENT_SPECS.invoice} id="i-1" draft={false} />);
    fireEvent.click(screen.getByRole('button', { name: 'Email' }));
    expect(invoke).not.toHaveBeenCalled();
    const ask = screen.getByRole('alertdialog', { name: 'Email this invoice?' });
    fireEvent.click(within(ask).getByRole('button', { name: 'Send' }));
    await waitFor(() => expect(push).toHaveBeenCalledWith('Sent to ada@example.com', 'success'));
    expect(invoke).toHaveBeenCalledWith('emailSalesDocument', { document: 'invoice', id: 'i-1' });
    expect(invalidate).toHaveBeenCalledWith('sales:invoice-email:');
    expect(screen.queryByRole('alertdialog')).toBeNull();
  });

  it('keeps the question open and says why when it was not sent', async () => {
    invoke.mockRejectedValue(new Error('the customer has no email address'));
    render(<EmailDocumentButton spec={DOCUMENT_SPECS.quotation} id="q-1" draft />);
    fireEvent.click(screen.getByRole('button', { name: 'Email' }));
    expect(screen.getByText(/marks the quotation as sent/)).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Send' }));
    await waitFor(() =>
      expect(push).toHaveBeenCalledWith(expect.stringContaining('no email address'), 'error'),
    );
    expect(screen.getByRole('alertdialog')).toBeTruthy();
  });
});

describe('InvoiceEmailState', () => {
  const at = '2026-10-04T12:00:00Z';

  it('says in a sentence what came of the email', () => {
    expect(invoiceEmailText({ state: '' })).toBeNull();
    expect(invoiceEmailText({ state: 'queued' })).toBe('Waiting to be sent to the customer.');
    expect(invoiceEmailText({ state: 'queued', problem: 'x', next_attempt_at: at })).toBe(
      `Could not be delivered yet. It is tried again at ${formatDateTime(at)}.`,
    );
    expect(invoiceEmailText({ state: 'sent', sent_to: 'a@b.c', sent_at: at })).toBe(
      `Sent to a@b.c on ${formatDateTime(at)}.`,
    );
    expect(
      invoiceEmailText({ state: 'sent', sent_to: 'a@b.c', sent_at: at, problem: 'Not all.' }),
    ).toBe(`Sent to a@b.c on ${formatDateTime(at)}. Not all.`);
    expect(invoiceEmailText({ state: 'failed', problem: 'No address.' })).toBe(
      'Not sent. No address.',
    );
  });

  it('shows nothing for an invoice nobody emailed, and a retry when it cannot tell', () => {
    read.data = { state: '' };
    const view = render(<InvoiceEmailState id="i-1" />);
    expect(view.container.innerHTML).toBe('');
    read.data = undefined;
    read.error = 'Offline';
    view.rerender(<InvoiceEmailState id="i-1" />);
    fireEvent.click(screen.getByRole('button', { name: 'Try again' }));
    expect(reload).toHaveBeenCalled();
  });
});
