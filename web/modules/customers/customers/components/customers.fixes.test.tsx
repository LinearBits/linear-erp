// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';

const api = vi.hoisted(() => ({
  finishFollowUp: vi.fn(),
  convertEnquiry: vi.fn(),
  saveContact: vi.fn(),
  recordConsent: vi.fn(),
  mergeCustomers: vi.fn(),
  logInteraction: vi.fn(),
  saveCustomerPage: vi.fn(),
}));

const pending = <T,>() => {
  let resolve!: (value: T) => void;
  const promise = new Promise<T>((res) => {
    resolve = res;
  });
  return { promise, resolve };
};

vi.mock('../lib/enquiries', async (orig) => ({
  ...(await orig<typeof import('../lib/enquiries')>()),
  finishFollowUp: api.finishFollowUp,
  convertEnquiry: api.convertEnquiry,
  fetchLikelyCustomers: vi.fn(async () => []),
}));

vi.mock('../lib/contacts', async (orig) => ({
  ...(await orig<typeof import('../lib/contacts')>()),
  fetchContacts: vi.fn(async () => []),
  saveContact: api.saveContact,
}));

vi.mock('../lib/consent', async (orig) => ({
  ...(await orig<typeof import('../lib/consent')>()),
  fetchConsents: vi.fn(async () => []),
  recordConsent: api.recordConsent,
}));

vi.mock('../lib/merge', async (orig) => ({
  ...(await orig<typeof import('../lib/merge')>()),
  mergeCustomers: api.mergeCustomers,
}));

vi.mock('../lib/customerApi', async (orig) => ({
  ...(await orig<typeof import('../lib/customerApi')>()),
  fetchInteractions: vi.fn(async () => ({ items: [], total: 0 })),
  logInteraction: api.logInteraction,
}));

vi.mock('../lib/customerPage', async (orig) => ({
  ...(await orig<typeof import('../lib/customerPage')>()),
  getCustomerPage: vi.fn(),
  saveCustomerPage: api.saveCustomerPage,
  listCustomerPageVisits: vi.fn(async () => []),
}));

vi.mock('@erp/hooks/useErpSession', () => ({
  useErpCan: () => () => true,
  useErpCurrency: () => 'USD',
}));

vi.mock('@erp-platform/api/useErpResource', () => ({
  invalidateErpResources: vi.fn(),
  useErpResource: (key: string | null) => {
    if (key?.startsWith('customers:merge:')) {
      return {
        data: {
          keep: { id: 'cu-1', full_name: 'Alice' },
          joined: { id: 'cu-2', full_name: 'Bob' },
          records: [],
          takes_over: [],
          blocked: '',
        },
        loading: false,
        error: null,
        reload: vi.fn(),
      };
    }
    if (key === 'fn:getCustomerPage:') {
      return {
        data: { open: true, link: 'demo', message: 'Hi', link_ttl_minutes: 60 },
        loading: false,
        error: null,
        reload: vi.fn(),
        mutateOptimistic: vi.fn(),
      };
    }
    if (key?.startsWith('customers:contacts:') || key?.startsWith('customers:consents:')) {
      return { data: [], loading: false, error: null, reload: vi.fn() };
    }
    return {
      data: { items: [], total: 0 },
      loading: false,
      error: null,
      reload: vi.fn(),
    };
  },
}));

import { ConsentSection } from './ConsentSection';
import { ContactsSection } from './ContactsSection';
import { ConvertEnquirySheet } from './ConvertEnquirySheet';
import { CustomerPageSettings } from './CustomerPageSettings';
import { InteractionsPanel } from './InteractionsPanel';
import { MergeSheet } from './MergeSheet';
import { NextStepSheet } from './NextStepSheet';

afterEach(() => {
  cleanup();
  vi.clearAllMocks();
});

describe('customer sheets and forms while saving', () => {
  it('marks NextStepSheet form inert while saving', () => {
    const p = pending<void>();
    api.finishFollowUp.mockReturnValueOnce(p.promise);
    render(
      <NextStepSheet
        today="2026-12-01"
        item={{
          kind: 'enquiry',
          id: 'enq-1',
          name: 'Ana',
          about: 'Order',
          due_on: '2026-12-02',
          todo: 'Call',
        }}
        onClose={vi.fn()}
        scheduling
      />,
    );
    const form = document.querySelector('form') as HTMLFormElement;
    expect(form.inert).toBe(false);
    fireEvent.click(screen.getByRole('button', { name: 'Save next step' }));
    expect(form.inert).toBe(true);
    p.resolve();
  });

  it('marks ConvertEnquirySheet form inert while converting', () => {
    const p = pending<{ customer_id: string }>();
    api.convertEnquiry.mockReturnValueOnce(p.promise);
    render(
      <MemoryRouter>
        <ConvertEnquirySheet
          record={{ id: 'enq-1', customer_id: 'cu-1', name: 'Quote' }}
          onClose={vi.fn()}
        />
      </MemoryRouter>,
    );
    const form = document.querySelector('form') as HTMLFormElement;
    expect(form.inert).toBe(false);
    fireEvent.click(screen.getByRole('button', { name: 'Continue' }));
    expect(form.inert).toBe(true);
    p.resolve({ customer_id: 'cu-1' });
  });

  it('marks ContactsSection modal form inert while saving', () => {
    const p = pending<void>();
    api.saveContact.mockReturnValueOnce(p.promise);
    render(<ContactsSection customerId="cu-1" record={{ id: 'cu-1', email: 'a@b.com' }} />);
    fireEvent.click(screen.getByRole('button', { name: 'Add a person' }));
    fireEvent.change(screen.getByLabelText(/^Name/), { target: { value: 'Maria' } });
    const form = document.querySelector('form') as HTMLFormElement;
    expect(form.inert).toBe(false);
    fireEvent.click(screen.getByRole('button', { name: 'Save' }));
    expect(form.inert).toBe(true);
    p.resolve();
  });

  it('marks ConsentSection modal form inert while saving', () => {
    const p = pending<void>();
    api.recordConsent.mockReturnValueOnce(p.promise);
    render(<ConsentSection customerId="cu-1" record={{ id: 'cu-1' }} />);
    fireEvent.click(screen.getByRole('button', { name: 'Record an answer' }));
    const form = document.querySelector('form') as HTMLFormElement;
    expect(form.inert).toBe(false);
    fireEvent.click(screen.getByRole('button', { name: 'Record' }));
    expect(form.inert).toBe(true);
    p.resolve();
  });

  it('marks MergeSheet body inert while merging', () => {
    const p = pending<void>();
    api.mergeCustomers.mockReturnValueOnce(p.promise);
    render(<MergeSheet first="cu-1" second="cu-2" onClose={vi.fn()} onMerged={vi.fn()} />);
    fireEvent.click(screen.getByRole('button', { name: 'Merge' }));
    expect(document.querySelector('[inert]')).toBeTruthy();
    p.resolve();
  });

  it('marks InteractionsPanel form inert while logging an interaction', () => {
    const p = pending<void>();
    api.logInteraction.mockReturnValueOnce(p.promise);
    render(<InteractionsPanel customerId="cu-1" canLog />);
    fireEvent.click(screen.getAllByRole('button', { name: 'Log interaction' })[0]!);
    const form = screen.getByRole('form', { name: 'Log an interaction' }) as HTMLFormElement;
    fireEvent.change(screen.getByLabelText(/^Subject/), { target: { value: 'Follow up' } });
    fireEvent.change(screen.getByLabelText(/^What happened/), {
      target: { value: 'Spoke on phone' },
    });
    expect(form.inert).toBe(false);
    fireEvent.submit(form);
    expect(form.inert).toBe(true);
    p.resolve();
  });

  it('disables message textarea in CustomerPageSettings while saving', () => {
    const p = pending<{ open: boolean; link: string; message: string }>();
    api.saveCustomerPage.mockReturnValueOnce(p.promise);
    render(<CustomerPageSettings onChanged={vi.fn()} />);
    const box = screen.getByRole('textbox') as HTMLTextAreaElement;
    fireEvent.change(box, { target: { value: 'Updated note' } });
    expect(box.disabled).toBe(false);
    fireEvent.click(screen.getByRole('button', { name: 'Save' }));
    expect(box.disabled).toBe(true);
    p.resolve({ open: true, link: 'demo', message: 'Updated note' });
  });
});
