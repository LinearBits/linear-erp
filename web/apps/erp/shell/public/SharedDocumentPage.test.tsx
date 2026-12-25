// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { MemoryRouter, useLocation } from 'react-router-dom';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import { ErpApiError } from '@erp-platform/api/http';
import type { SharedDocument } from '@erp/platform/sharedDocumentApi';
import { SharedDocumentPage } from './SharedDocumentPage';

const api = vi.hoisted(() => ({
  fetchSharedDocument: vi.fn(),
  downloadSharedPdf: vi.fn(),
  answerQuotation: vi.fn(),
  payShared: vi.fn(),
  fetchSharedPaid: vi.fn(),
}));
vi.mock('@erp/platform/sharedDocumentApi', async (original) => ({
  ...(await original<typeof import('@erp/platform/sharedDocumentApi')>()),
  ...api,
}));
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

function Where() {
  const { pathname, search, hash } = useLocation();
  return <output aria-label="Address">{`${pathname}${search}${hash}`}</output>;
}

const open = (path = '/erp/shared#secret-token') =>
  render(
    <MemoryRouter initialEntries={[path]}>
      <SharedDocumentPage />
      <Where />
    </MemoryRouter>,
  );

const KEPT = 'erp:shared-document-paying';
const payable = (online: SharedDocument['online']): SharedDocument => ({ ...invoice, online });
const leave = () => vi.spyOn(window.location, 'assign').mockImplementation(() => undefined);

beforeEach(() => api.fetchSharedDocument.mockResolvedValue(quotation));
afterEach(() => {
  cleanup();
  vi.resetAllMocks();
  vi.restoreAllMocks();
  window.sessionStorage.clear();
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
  expect(screen.queryByRole('button', { name: /^Pay / })).toBeNull();
  expect(screen.queryByRole('region', { name: 'Pay online' })).toBeNull();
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

it('sends the reader to the payment page for what the server says is due', async () => {
  api.fetchSharedDocument.mockResolvedValue(
    payable({ state: 'ready', amount: 'EGP 400.00', partly: true }),
  );
  api.payShared.mockResolvedValue({ url: 'https://checkout.stripe.com/c/pay/cs_test_1' });
  const assign = leave();
  open();
  const panel = await screen.findByRole('region', { name: 'Pay online' });
  expect(panel.textContent).toContain('Part of this invoice is paid. EGP 400.00 is still due.');
  expect(panel.textContent).toContain('Nile Barber does not see your card or bank details.');
  expect(screen.getByText('How to pay EGP 400.00')).toBeTruthy();
  fireEvent.click(screen.getByRole('button', { name: 'Pay EGP 400.00 now' }));
  await waitFor(() =>
    expect(assign).toHaveBeenCalledWith('https://checkout.stripe.com/c/pay/cs_test_1'),
  );
  expect(api.payShared).toHaveBeenCalledWith('secret-token');
  expect(window.sessionStorage.getItem(KEPT)).toBe('secret-token');
  expect(api.fetchSharedPaid).not.toHaveBeenCalled();
});

it('does not call an invoice part paid when nothing was paid', async () => {
  api.fetchSharedDocument.mockResolvedValue(payable({ state: 'ready', amount: 'EGP 400.00' }));
  open();
  const panel = await screen.findByRole('region', { name: 'Pay online' });
  expect(screen.getByRole('button', { name: 'Pay EGP 400.00 now' })).toBeTruthy();
  expect(panel.textContent).not.toContain('Part of this invoice is paid');
});

it('leaves for no address that is not a secure page, and reads again when refused', async () => {
  api.fetchSharedDocument.mockResolvedValue(payable({ state: 'ready', amount: 'EGP 400.00' }));
  api.payShared.mockResolvedValueOnce({ url: 'javascript:alert(1)' });
  const assign = leave();
  open();
  fireEvent.click(await screen.findByRole('button', { name: 'Pay EGP 400.00 now' }));
  await screen.findByText('The payment page could not be opened. Please try again.');

  api.payShared.mockRejectedValueOnce(new ErpApiError('This invoice was just paid.', 409));
  api.fetchSharedPaid.mockResolvedValue(payable({ state: 'paid', at: '2027-01-05T09:00:00Z' }));
  fireEvent.click(screen.getByRole('button', { name: 'Pay EGP 400.00 now' }));
  await screen.findByText(/^Payment received on .*2027\. Thank you\.$/);
  expect(screen.getByText('This invoice was just paid.')).toBeTruthy();
  expect(screen.queryByRole('button', { name: /^Pay / })).toBeNull();
  expect(assign).not.toHaveBeenCalled();
});

it('believes the server, not the address, about a payment', async () => {
  window.sessionStorage.setItem(KEPT, 'secret-token');
  api.fetchSharedPaid.mockResolvedValue(payable({ state: 'ready', amount: 'EGP 400.00' }));
  open('/erp/shared?pay=done');
  await screen.findByText(/^We have not heard that you paid yet\./);
  expect(screen.queryByText(/Payment received/)).toBeNull();
  expect(api.fetchSharedPaid).toHaveBeenCalledWith('secret-token', expect.anything());
  expect(api.fetchSharedDocument).not.toHaveBeenCalled();
  expect(screen.getByLabelText('Address').textContent).toBe('/erp/shared#secret-token');
  expect(window.sessionStorage.getItem(KEPT)).toBeNull();

  api.fetchSharedPaid.mockResolvedValue(payable({ state: 'paid', at: '2027-01-05T09:00:00Z' }));
  fireEvent.click(screen.getByRole('button', { name: 'Check again' }));
  await screen.findByText(/^Payment received on .*2027\. Thank you\.$/);
  expect(api.fetchSharedPaid).toHaveBeenCalledTimes(2);
  expect(screen.queryByRole('button', { name: /^Pay / })).toBeNull();
});

it('says where a payment stands', async () => {
  const shows = async (online: SharedDocument['online'], path: string, text: RegExp) => {
    window.sessionStorage.setItem(KEPT, 'secret-token');
    api.fetchSharedDocument.mockResolvedValue(payable(online));
    api.fetchSharedPaid.mockResolvedValue(payable(online));
    open(path);
    await screen.findByText(text);
    const paying = screen.queryByRole('button', { name: /^Pay / });
    cleanup();
    // A page that was closed lets go of what it read a tick later.
    await new Promise((resolve) => setTimeout(resolve, 5));
    return paying !== null;
  };
  const here = '/erp/shared#secret-token';
  expect(await shows({ state: 'processing' }, here, /^Your payment is on its way\./)).toBe(false);
  expect(
    await shows(
      { state: 'received' },
      here,
      /Nile Barber is checking it against this invoice\. You do/,
    ),
  ).toBe(false);
  expect(
    await shows(
      { state: 'ready', amount: 'EGP 400.00', last: 'expired' },
      here,
      /^The payment page you opened has closed\. No money was taken\./,
    ),
  ).toBe(true);
  expect(
    await shows(
      { state: 'ready', amount: 'EGP 400.00', last: 'failed' },
      '/erp/shared?pay=done',
      /^Your last payment did not go through\. No money was taken\./,
    ),
  ).toBe(true);
  expect(
    await shows(
      { state: 'ready', amount: 'EGP 400.00' },
      '/erp/shared?pay=back',
      /^You came back without paying\./,
    ),
  ).toBe(true);
});

it('asks for the link again when the tab lost it while its reader paid', async () => {
  open('/erp/shared?pay=done');
  await screen.findByText('Open your link again');
  expect(api.fetchSharedDocument).not.toHaveBeenCalled();
  expect(api.fetchSharedPaid).not.toHaveBeenCalled();
  expect(screen.queryByText(/Payment received/)).toBeNull();
});
