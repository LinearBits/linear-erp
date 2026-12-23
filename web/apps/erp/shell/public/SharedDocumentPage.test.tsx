// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import { ErpApiError } from '@erp-platform/api/http';
import type { SharedDocument } from '@erp/platform/sharedDocumentApi';
import { SharedDocumentPage } from './SharedDocumentPage';

const api = vi.hoisted(() => ({
  fetchSharedDocument: vi.fn(),
  downloadSharedPdf: vi.fn(),
  answerQuotation: vi.fn(),
}));
vi.mock('@erp/platform/sharedDocumentApi', () => api);
const printElement = vi.hoisted(() => vi.fn());
vi.mock('@erp/components/printFrame', () => ({ printElement }));

const quotation: SharedDocument = {
  document: 'quotation',
  title: 'Quotation',
  number: 'QT-7',
  seller: { name: 'Nile Barber', details: ['12 Nile St', 'Tax ID 1'] },
  parties: [{ label: 'Bill to', name: 'Nour Adel' }],
  facts: [{ label: 'Valid until', value: '12 Jan 2027' }],
  lines: {
    columns: [{ title: 'Item' }, { title: 'Qty', number: true }, { title: 'Amount', number: true }],
    rows: [{ cells: [{ text: 'Chair', detail: 'Oak' }, { text: '2' }, { text: 'EGP 500.00' }] }],
  },
  totals: [{ label: 'Total', amount: 'EGP 500.00', strong: true }],
  quotation: { state: 'open' },
  version: 'v1',
  expires_at: '2027-02-01T22:00:00Z',
};
const invoice: SharedDocument = {
  ...quotation,
  document: 'invoice',
  title: 'Invoice',
  number: 'INV-7',
  quotation: undefined,
  settled: [
    { label: 'Paid', amount: 'EGP 100.00' },
    { label: 'Balance due', amount: 'EGP 400.00', strong: true },
  ],
  qr: 'AQtOaWxlIEJhcmJlcg==',
  pay: { amount: 'EGP 400.00', instructions: 'Bank of Nile\nIBAN EG12' },
} as SharedDocument;

const open = (path = '/erp/shared#secret-token') =>
  render(
    <MemoryRouter initialEntries={[path]}>
      <SharedDocumentPage />
    </MemoryRouter>,
  );

beforeEach(() => api.fetchSharedDocument.mockResolvedValue(quotation));
afterEach(() => {
  cleanup();
  vi.resetAllMocks();
});

it('shows an invoice with what is due and how to pay it, to print or download', async () => {
  api.fetchSharedDocument.mockResolvedValue(invoice);
  api.downloadSharedPdf.mockResolvedValue(undefined);
  open();
  await screen.findByRole('article', { name: 'Invoice INV-7' });
  expect(api.fetchSharedDocument.mock.calls[0]?.[0]).toBe('secret-token');
  expect(document.title).toBe('Invoice INV-7 · Nile Barber');
  expect(screen.getByText('How to pay EGP 400.00')).toBeTruthy();
  expect(screen.getByRole('img', { name: /tax number/ })).toBeTruthy();
  expect(screen.getByText(/IBAN EG12/)).toBeTruthy();
  expect(screen.queryByRole('button', { name: 'Accept quotation' })).toBeNull();
  fireEvent.click(screen.getByRole('button', { name: 'Print' }));
  expect(printElement).toHaveBeenCalledWith(expect.any(HTMLElement), 'Invoice INV-7');
  fireEvent.click(screen.getByRole('button', { name: 'Download PDF' }));
  await waitFor(() => expect(api.downloadSharedPdf).toHaveBeenCalledWith('secret-token'));
});

it('accepts a quotation with the name typed, after asking', async () => {
  api.answerQuotation.mockResolvedValue({
    ...quotation,
    quotation: { state: 'accepted', name: 'Nour Adel', at: '2027-01-05T09:00:00Z' },
    version: 'v2',
  });
  open();
  fireEvent.click(await screen.findByRole('button', { name: 'Accept quotation' }));
  expect(screen.getByText('Enter your name.')).toBeTruthy();
  expect(screen.queryByRole('heading', { name: 'Accept Quotation QT-7?' })).toBeNull();

  fireEvent.change(screen.getByLabelText(/^Your full name/), { target: { value: 'Nour Adel' } });
  fireEvent.change(screen.getByLabelText(/^Note/), { target: { value: 'After 5' } });
  fireEvent.click(screen.getByRole('button', { name: 'Accept quotation' }));
  await screen.findByRole('heading', { name: 'Accept Quotation QT-7?' });
  expect(api.answerQuotation).not.toHaveBeenCalled();
  fireEvent.click(screen.getByRole('button', { name: 'Accept' }));
  await screen.findByText(/^This quotation was accepted by Nour Adel on /);
  expect(api.answerQuotation).toHaveBeenCalledWith({
    token: 'secret-token',
    decision: 'accepted',
    name: 'Nour Adel',
    note: 'After 5',
    version: 'v1',
  });
  expect(screen.queryByRole('button', { name: 'Accept quotation' })).toBeNull();
});

it('reads the quotation again when it was changed meanwhile', async () => {
  api.answerQuotation.mockRejectedValue(new ErpApiError('This quotation was changed.', 409));
  open();
  fireEvent.change(await screen.findByLabelText(/^Your full name/), { target: { value: 'Nour' } });
  fireEvent.click(screen.getByRole('button', { name: 'Decline' }));
  await screen.findByRole('heading', { name: 'Decline this quotation?' });
  const confirm = screen.getAllByRole('button', { name: 'Decline' }).at(-1);
  if (confirm) fireEvent.click(confirm);
  await screen.findByText('This quotation was changed.');
  api.fetchSharedDocument.mockResolvedValue({ ...quotation, quotation: { state: 'accepted' } });
  fireEvent.click(screen.getByRole('button', { name: 'Show the current quotation' }));
  await screen.findByText('This quotation was accepted.');
});

it('tells a dead link from a lost connection', async () => {
  api.fetchSharedDocument.mockRejectedValue(new ErpApiError('This link does not work.', 404));
  open();
  await screen.findByText('This link does not work.');
  expect(screen.queryByRole('button', { name: 'Try again' })).toBeNull();
  cleanup();
  api.fetchSharedDocument.mockRejectedValueOnce(new ErpApiError('No connection.', 0));
  open('/erp/shared#%E0%A4%A');
  fireEvent.click(await screen.findByRole('button', { name: 'Try again' }));
  await waitFor(() => expect(api.fetchSharedDocument).toHaveBeenCalledTimes(3));
});
