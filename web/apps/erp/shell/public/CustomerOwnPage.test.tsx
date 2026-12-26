// @vitest-environment happy-dom
import { act, cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { MemoryRouter, Route, Routes, useLocation } from 'react-router-dom';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import { ErpApiError } from '@erp-platform/api/http';
import type { CustomerPageView } from '@erp/platform/customerPageApi';
import { CustomerOwnPage } from './CustomerOwnPage';

/** A page that was closed lets go of what it read a tick later. */
const closed = () => new Promise((resolve) => setTimeout(resolve, 5));

const api = vi.hoisted(() => ({
  fetchCustomerWelcome: vi.fn(),
  askForMyPage: vi.fn(),
  openMyPage: vi.fn(),
  fetchMyPage: vi.fn(),
  fetchMyDocument: vi.fn(),
  fetchMyDocumentPaid: vi.fn(),
  payMyDocument: vi.fn(),
  downloadMyDocument: vi.fn(),
  fetchMyTicket: vi.fn(),
  leaveMyPage: vi.fn(),
}));
vi.mock('@erp/platform/customerPageApi', async (original) => ({
  ...(await original<typeof import('@erp/platform/customerPageApi')>()),
  ...api,
}));
vi.mock('@erp/components/printFrame', () => ({ printElement: vi.fn() }));

const company = { name: 'Nile Barber', phone: '+20 2 555' };
const page: CustomerPageView = {
  company,
  customer: 'Mona Adel',
  ends_at: new Date(Date.now() + 3_600_000).toISOString(),
  papers: {
    invoices: [
      {
        document: 'invoice',
        id: 'i.1',
        title: 'Invoice',
        number: 'INV-1',
        date: '4 May 2026',
        status: 'sent',
        total: 'EGP 114.00',
        owed: 'EGP 100.00',
        due: '20 May 2026',
        overdue: true,
      },
      {
        document: 'invoice',
        id: 'i2',
        title: 'Credit note',
        number: 'CN-1',
        date: '5 May 2026',
        status: 'sent',
        total: 'EGP 10.00',
      },
    ],
    orders: [],
    purchases: null,
  },
  points: {
    points: 40,
    tier: 'Gold',
    changes: [{ at: '2026-05-04T10:00:00Z', points: 40, why: 'Earned' }],
  },
  tickets: [
    {
      id: 't1',
      number: 'T-1',
      subject: 'The drawer jams',
      status: 'open',
      opened_at: '2026-05-04T10:00:00Z',
    },
  ],
  most: 50,
};
const gone = (text: string) => new ErpApiError(text, 404);

function Where() {
  const { pathname, search, hash } = useLocation();
  return <output aria-label="Address">{`${pathname}${search}${hash}`}</output>;
}
const open = (path: string) =>
  render(
    <MemoryRouter initialEntries={[path]}>
      <Routes>
        <Route path="/erp/my/:link" element={<CustomerOwnPage />} />
      </Routes>
      <Where />
    </MemoryRouter>,
  );
const address = () => screen.getByLabelText('Address').textContent;

beforeEach(() => {
  api.fetchCustomerWelcome.mockResolvedValue({ company, message: 'Ask at the desk.' });
  api.fetchMyPage.mockResolvedValue(page);
  api.leaveMyPage.mockResolvedValue({});
});
afterEach(() => {
  cleanup();
  window.sessionStorage.clear();
  vi.useRealTimers();
  vi.resetAllMocks();
  vi.restoreAllMocks();
});

it('emails a link to the address typed and never says whether it is known', async () => {
  api.askForMyPage.mockResolvedValue({ sent: true });
  open('/erp/my/shop');
  expect(await screen.findByText('Ask at the desk.')).toBeTruthy();
  expect(document.title).toBe('Your page · Nile Barber');
  fireEvent.change(screen.getByLabelText(/^Your email address/), {
    target: { value: ' mona@example.com ' },
  });
  fireEvent.click(screen.getByRole('button', { name: 'Email me my link' }));
  expect(await screen.findByText('Check your email')).toBeTruthy();
  expect(api.askForMyPage).toHaveBeenCalledWith('shop', 'mona@example.com');
  expect(screen.getByText(/^If Nile Barber has mona@example.com/)).toBeTruthy();
  fireEvent.click(screen.getByRole('button', { name: 'Use another address' }));
  expect(screen.getByLabelText(/^Your email address/)).toBeTruthy();
});

it('says when nothing could be sent, and when the page is closed', async () => {
  api.askForMyPage.mockRejectedValue(new ErpApiError('Too many requests.', 429));
  const view = open('/erp/my/shop');
  fireEvent.change(await screen.findByLabelText(/^Your email address/), {
    target: { value: 'mona@example.com' },
  });
  fireEvent.click(screen.getByRole('button', { name: 'Email me my link' }));
  expect(await screen.findByText('Too many requests.')).toBeTruthy();
  view.unmount();
  await closed();

  api.fetchCustomerWelcome.mockRejectedValue(gone('This page is not available.'));
  open('/erp/my/shop');
  expect(await screen.findByText('This page is not available.')).toBeTruthy();
  expect(screen.queryByRole('button')).toBeNull();
});

it('uses an emailed link up only when it is pressed, and drops it from the address', async () => {
  api.openMyPage.mockResolvedValue({ session: 's-1', ends_at: page.ends_at });
  const view = open('/erp/my/shop#one-time');
  const press = await screen.findByRole('button', { name: 'Open my page' });
  expect(api.openMyPage).not.toHaveBeenCalled();
  fireEvent.click(press);
  expect(await screen.findByRole('heading', { name: 'Mona Adel' })).toBeTruthy();
  expect(api.openMyPage).toHaveBeenCalledWith('one-time');
  expect(api.fetchMyPage.mock.calls[0]?.[0]).toBe('s-1');
  expect(address()).toBe('/erp/my/shop');

  // A reload of the tab keeps the visit. Another company's page has none.
  view.unmount();
  const again = open('/erp/my/shop');
  expect(await screen.findByRole('heading', { name: 'Mona Adel' })).toBeTruthy();
  again.unmount();
  open('/erp/my/other');
  expect(await screen.findByLabelText(/^Your email address/)).toBeTruthy();
});

it('offers a new link when the emailed one is used up', async () => {
  api.openMyPage.mockRejectedValue(gone('This link does not work any more.'));
  open('/erp/my/shop#used');
  fireEvent.click(await screen.findByRole('button', { name: 'Open my page' }));
  expect(await screen.findByText('This link does not work any more.')).toBeTruthy();
  expect(screen.getByRole('button', { name: 'Email me my link' })).toBeTruthy();
  expect(address()).toBe('/erp/my/shop');
});

it('lists what the company has on file and opens a document and a request', async () => {
  window.sessionStorage.setItem('erp:customer-visit:shop', 's-1');
  api.fetchMyDocument.mockResolvedValue({
    document: 'invoice',
    title: 'Invoice',
    number: 'INV-1',
    seller: { name: 'Nile Barber' },
    lines: { columns: [{ title: 'Item' }], rows: [{ cells: [{ text: 'Tea' }] }] },
    version: 'v',
  });
  api.downloadMyDocument.mockResolvedValue(undefined);
  api.fetchMyTicket.mockResolvedValue({
    ...page.tickets?.[0],
    messages: [
      { at: '2026-05-04T10:00:00Z', mine: true, text: 'It is stuck.' },
      { at: '2026-05-05T10:00:00Z', mine: false, text: 'We ordered the part.' },
    ],
  });
  open('/erp/my/shop');
  const list = within(await screen.findByRole('list', { name: 'Papers' }));
  expect(list.getByText('EGP 100.00 to pay by 20 May 2026')).toBeTruthy();
  expect(list.getByText('Overdue')).toBeTruthy();
  expect(list.getByText('Issued')).toBeTruthy();
  expect(screen.queryByRole('button', { name: /^Purchases/ })).toBeNull();

  fireEvent.click(list.getByRole('button', { name: /Invoice INV-1/ }));
  expect(await screen.findByRole('article', { name: 'Invoice INV-1' })).toBeTruthy();
  expect(api.fetchMyDocument.mock.calls[0]?.slice(0, 2)).toEqual([
    's-1',
    { document: 'invoice', id: 'i.1' },
  ]);
  fireEvent.click(screen.getByRole('button', { name: 'Download PDF' }));
  await waitFor(() =>
    expect(api.downloadMyDocument).toHaveBeenCalledWith('s-1', { document: 'invoice', id: 'i.1' }),
  );
  fireEvent.click(screen.getByRole('button', { name: 'Back' }));

  fireEvent.click(screen.getByRole('button', { name: /^Orders/ }));
  expect(screen.getByText('No orders yet')).toBeTruthy();
  fireEvent.click(screen.getByRole('button', { name: /^Points/ }));
  expect(screen.getByText('+40')).toBeTruthy();
  fireEvent.click(screen.getByRole('button', { name: /^Support/ }));
  fireEvent.click(screen.getByRole('button', { name: /The drawer jams/ }));
  const messages = within(await screen.findByRole('list', { name: 'Messages' }));
  expect(messages.getByText(/^You, /)).toBeTruthy();
  expect(messages.getByText('We ordered the part.')).toBeTruthy();
});

it('leaves, and ends by itself when the visit is over', async () => {
  window.sessionStorage.setItem('erp:customer-visit:shop', 's-1');
  const view = open('/erp/my/shop');
  fireEvent.click(await screen.findByRole('button', { name: 'Leave' }));
  expect(await screen.findByText(/^You have left your page/)).toBeTruthy();
  expect(api.leaveMyPage).toHaveBeenCalledWith('s-1');
  expect(window.sessionStorage.length).toBe(0);
  view.unmount();

  vi.useFakeTimers({ shouldAdvanceTime: true });
  api.fetchMyPage.mockResolvedValueOnce({
    ...page,
    ends_at: new Date(Date.now() + 60_000).toISOString(),
  });
  api.fetchMyPage.mockRejectedValue(gone('Your visit has ended.'));
  window.sessionStorage.setItem('erp:customer-visit:shop', 's-2');
  open('/erp/my/shop');
  await screen.findByRole('heading', { name: 'Mona Adel' });
  await act(() => vi.advanceTimersByTimeAsync(62_000));
  expect(await screen.findByText('Your visit has ended.')).toBeTruthy();
  expect(screen.queryByText('Mona Adel')).toBeNull();
});

it('tells a missing document from a visit that ended', async () => {
  window.sessionStorage.setItem('erp:customer-visit:shop', 's-1');
  api.fetchMyDocument.mockRejectedValue(gone('This is not available.'));
  const view = open('/erp/my/shop?open=invoice.x');
  expect(await screen.findByText('This is not available.')).toBeTruthy();
  await waitFor(() => expect(api.fetchMyPage).toHaveBeenCalledTimes(2));
  expect(screen.getByRole('button', { name: 'Back' })).toBeTruthy();
  view.unmount();
  await closed();

  api.fetchMyPage.mockReset();
  api.fetchMyPage.mockResolvedValueOnce(page).mockRejectedValue(gone('Your visit has ended.'));
  open('/erp/my/shop?open=ticket.t1');
  api.fetchMyTicket.mockRejectedValue(gone('Your visit has ended.'));
  expect(await screen.findByRole('button', { name: 'Email me my link' })).toBeTruthy();
});

it('pays an invoice online and comes back to it', async () => {
  const paper = { document: 'invoice', id: 'i.1' };
  const invoice = {
    document: 'invoice',
    title: 'Invoice',
    number: 'INV-1',
    seller: { name: 'Nile Barber' },
    lines: { columns: [{ title: 'Item' }], rows: [{ cells: [{ text: 'Tea' }] }] },
    version: 'v',
  };
  window.sessionStorage.setItem('erp:customer-visit:shop', 's-1');
  api.fetchMyDocument.mockResolvedValue({
    ...invoice,
    online: { state: 'ready', amount: 'EGP 100.00' },
  });
  api.payMyDocument.mockResolvedValue({ url: 'https://checkout.stripe.com/c/pay/cs_test_1' });
  const assign = vi.spyOn(window.location, 'assign').mockImplementation(() => undefined);
  const view = open('/erp/my/shop?open=invoice.i.1');
  fireEvent.click(await screen.findByRole('button', { name: 'Pay EGP 100.00 now' }));
  await waitFor(() =>
    expect(assign).toHaveBeenCalledWith('https://checkout.stripe.com/c/pay/cs_test_1'),
  );
  expect(api.payMyDocument).toHaveBeenCalledWith('s-1', paper);
  expect(api.fetchMyDocumentPaid).not.toHaveBeenCalled();
  view.unmount();
  await closed();

  // The payment service sends them back with nothing but `?pay=`.
  api.fetchMyDocument.mockClear();
  api.fetchMyDocumentPaid.mockResolvedValue({
    ...invoice,
    online: { state: 'paid', at: '2027-01-05T09:00:00Z' },
  });
  open('/erp/my/shop?pay=done');
  expect(await screen.findByText(/^Payment received on .*2027\. Thank you\.$/)).toBeTruthy();
  expect(api.fetchMyDocumentPaid.mock.calls[0]?.slice(0, 2)).toEqual(['s-1', paper]);
  expect(api.fetchMyDocument).not.toHaveBeenCalled();
  expect(address()).toBe('/erp/my/shop?open=invoice.i.1');
  expect(screen.queryByRole('button', { name: /^Pay / })).toBeNull();
  expect(window.sessionStorage.getItem('erp:customer-paying')).toBeNull();
});

it('claims no payment the server did not see', async () => {
  window.sessionStorage.setItem('erp:customer-visit:shop', 's-1');
  open('/erp/my/shop?pay=done');
  expect(await screen.findByRole('heading', { name: 'Mona Adel' })).toBeTruthy();
  expect(address()).toBe('/erp/my/shop');
  expect(screen.queryByText(/Payment received/)).toBeNull();
  expect(api.fetchMyDocumentPaid).not.toHaveBeenCalled();
});
