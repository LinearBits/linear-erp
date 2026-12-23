/**
 * @vitest-environment happy-dom
 */
import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { DocumentLink } from '@erp-platform/api/documentLinks';
import { resetErpResourcesForTests } from '@erp-platform/api/useErpResource';
import { QuotationAnswerSection, ShareLinkButton } from './ShareLinkButton';

const callErpFunction = vi.hoisted(() => vi.fn());
vi.mock('@erp-platform/api/client', async (importOriginal) => ({
  ...(await importOriginal<object>()),
  callErpFunction,
}));
vi.mock('@linearbits/sdk/ui', async (importOriginal) => ({
  ...(await importOriginal<object>()),
  useToast: () => ({ push: vi.fn() }),
}));
vi.mock('@erp/hooks/useErpSession', () => ({ useErpCan: () => () => true }));

const link: DocumentLink = {
  id: 'l1',
  sent_to: 'nour@example.com',
  created_at: '2027-01-02T10:00:00Z',
  expires_at: '2999-01-01T00:00:00Z',
  opens: [
    {
      device: 'Safari on iPhone',
      ip_address: '203.0.113.7',
      times: 3,
      first_opened_at: '2027-01-02T11:00:00Z',
      last_opened_at: '2027-01-03T11:00:00Z',
    },
  ],
};

/** Answers each function from `replies`, in the order they are asked for. */
const reply = (replies: Record<string, unknown>) =>
  callErpFunction.mockImplementation((name: string) => Promise.resolve(replies[name]));

const open = (canShare = true) => {
  render(
    <MemoryRouter>
      <ShareLinkButton document="invoice" id="i1" title="Invoice INV-7" canShare={canShare} />
    </MemoryRouter>,
  );
  fireEvent.click(screen.getByRole('button', { name: 'Share link' }));
};

beforeEach(() => {
  vi.clearAllMocks();
  resetErpResourcesForTests();
});
afterEach(cleanup);

describe('ShareLinkButton', () => {
  it('asks for nothing until it is opened, then shows who opened each link', async () => {
    reply({ listDocumentLinks: { enabled: true, links: [link] } });
    open();
    const list = await screen.findByRole('list', { name: 'Links' });
    expect(within(list).getByText('Emailed to nour@example.com')).toBeTruthy();
    expect(within(list).getByText('Works')).toBeTruthy();
    expect(within(list).getByText(/Safari on iPhone, 203\.0\.113\.7/)).toBeTruthy();
    expect(within(list).getByText(/Opened 3 times/)).toBeTruthy();
    expect(callErpFunction).toHaveBeenCalledTimes(1);
  });

  it('makes a link and shows its address once', async () => {
    reply({
      listDocumentLinks: { enabled: true, links: [] },
      createDocumentLink: { ...link, opens: [], url: 'https://shop.example.com/erp/shared#abc' },
    });
    open();
    fireEvent.click(await screen.findByRole('button', { name: 'Make a link' }));
    const address = await screen.findByLabelText(/^New link/);
    expect((address as HTMLInputElement).value).toBe('https://shop.example.com/erp/shared#abc');
    expect(screen.getByRole('button', { name: /Copy link/ })).toBeTruthy();
    expect(callErpFunction).toHaveBeenCalledWith('createDocumentLink', {
      document: 'invoice',
      id: 'i1',
    });
  });

  it('revokes a link after asking', async () => {
    reply({ listDocumentLinks: { enabled: true, links: [link] }, revokeDocumentLink: {} });
    open();
    fireEvent.click(await screen.findByRole('button', { name: 'Revoke' }));
    await screen.findByRole('heading', { name: 'Revoke this link?' });
    expect(callErpFunction).not.toHaveBeenCalledWith('revokeDocumentLink', expect.anything());
    const confirm = screen.getAllByRole('button', { name: 'Revoke' }).at(-1);
    if (confirm) fireEvent.click(confirm);
    await waitFor(() =>
      expect(callErpFunction).toHaveBeenCalledWith('revokeDocumentLink', { link_id: 'l1' }),
    );
  });

  it('says that links are off, and offers a viewer nothing to change', async () => {
    reply({ listDocumentLinks: { enabled: false, links: [link] } });
    open();
    await screen.findByText('Links are switched off');
    expect(screen.queryByRole('button', { name: 'Make a link' })).toBeNull();
    expect(screen.getByRole('link', { name: /Open settings/ })).toBeTruthy();
    cleanup();
    resetErpResourcesForTests();
    reply({
      listDocumentLinks: {
        enabled: true,
        links: [link, { ...link, id: 'l2', revoked_at: '2027-01-04T00:00:00Z' }],
      },
    });
    open(false);
    await screen.findByText('Revoked');
    expect(screen.queryByRole('button', { name: 'Revoke' })).toBeNull();
    expect(screen.queryByRole('button', { name: 'Make a link' })).toBeNull();
  });

  it('shows what the customer answered on the quotation', async () => {
    reply({
      listDocumentLinks: {
        enabled: true,
        links: [
          {
            ...link,
            decision: 'accepted',
            decided_at: '2027-01-05T09:00:00Z',
            decided_name: 'Nour Adel',
            decided_ip: '203.0.113.7',
            decision_note: 'Deliver after 5.',
          },
        ],
      },
    });
    render(<QuotationAnswerSection id="q1" />);
    await screen.findByText('Nour Adel');
    expect(screen.getByText('Deliver after 5.')).toBeTruthy();
    expect(screen.getByText(/from 203\.0\.113\.7/)).toBeTruthy();
  });
});
