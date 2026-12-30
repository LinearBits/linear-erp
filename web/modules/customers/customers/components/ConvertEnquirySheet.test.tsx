/** @vitest-environment happy-dom */
import { act, cleanup, fireEvent, render, screen } from '@testing-library/react';
import { MemoryRouter, useLocation } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';

const mocks = vi.hoisted(() => ({
  call: vi.fn(),
  likely: [] as unknown,
  error: null as string | null,
  denied: new Set<string>(),
}));
vi.mock('@linearbits/sdk/ui', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@linearbits/sdk/ui')>()),
  useToast: () => ({ push: vi.fn() }),
}));
vi.mock('@erp-platform/api/useErpResource', () => ({
  invalidateErpResources: vi.fn(),
  useErpResource: (key: string | null) => ({
    data: key ? mocks.likely : undefined,
    error: mocks.error,
    errorStatus: null,
    loading: false,
    reload: vi.fn(),
    updatedAt: null,
  }),
}));
vi.mock('@erp-platform/api/client', () => ({ callErpFunction: mocks.call }));
vi.mock('@erp/hooks/useErpSession', () => ({
  useErpCan: () => (permission: string) => !mocks.denied.has(permission),
  useErpCurrency: () => 'EGP',
}));

import { ConvertEnquirySheet } from './ConvertEnquirySheet';

afterEach(() => {
  cleanup();
  vi.clearAllMocks();
  mocks.likely = [];
  mocks.error = null;
  mocks.denied.clear();
});

function Where() {
  const at = useLocation();
  return <output>{at.pathname + at.search}</output>;
}

const show = (record = {}) =>
  render(
    <MemoryRouter>
      <ConvertEnquirySheet
        record={{ id: 'e1', person_name: 'Mona', status: 'new', ...record }}
        onClose={vi.fn()}
      />
      <Where />
    </MemoryRouter>,
  );
const go = () => act(async () => fireEvent.click(screen.getByRole('button', { name: 'Continue' })));

describe('An enquiry becomes a customer', () => {
  it('requires an explicit choice when the duplicate lookup fails', () => {
    mocks.error = 'Offline';
    show();
    expect(screen.getByText(/Could not check for existing customers/)).toBeTruthy();
    expect(screen.getByRole('button', { name: 'Continue' })).toHaveProperty('disabled', true);
    fireEvent.click(screen.getByRole('radio', { name: /Add Mona/ }));
    expect(screen.getByRole('button', { name: 'Continue' })).toHaveProperty('disabled', false);
  });

  it('starts a quotation for a known customer without a no-op switch', async () => {
    mocks.call.mockResolvedValue({ customer_id: 'c1', quotation_id: 'q1' });
    show({ customer_id: 'c1' });
    expect(screen.queryByRole('switch')).toBeNull();
    await go();
    expect(mocks.call).toHaveBeenCalledWith('convertEnquiry', {
      enquiry_id: 'e1',
      customer_id: 'c1',
      quotation: true,
    });
  });

  it('does not create an unnamed customer', () => {
    show({ person_name: '' });
    expect(screen.queryByRole('radio', { name: /new customer/ })).toBeNull();
    expect(screen.getByRole('button', { name: 'Continue' })).toHaveProperty('disabled', true);
  });

  it('adds a new customer with a quotation and opens it to add the lines', async () => {
    mocks.call.mockResolvedValue({ customer_id: 'c9', customer_added: true, quotation_id: 'q9' });
    show();
    expect(screen.getByRole<HTMLInputElement>('radio', { name: /Add Mona/ }).checked).toBe(true);
    await go();
    expect(mocks.call).toHaveBeenCalledWith('convertEnquiry', {
      enquiry_id: 'e1',
      quotation: true,
    });
    expect(screen.getByRole('status').textContent).toContain('/sales/compose?type=quotation&id=q9');
  });

  it('suggests the customer reached at the same number first', async () => {
    mocks.likely = [{ id: 'c1', full_name: 'Mona Said', phone: '+20 100' }];
    mocks.denied.add('quotations:create');
    mocks.call.mockResolvedValue({ customer_id: 'c1', customer_added: false });
    show();
    expect(screen.getByText('They may be a customer already')).toBeTruthy();
    expect(screen.queryByRole('switch')).toBeNull();
    await go();
    expect(mocks.call).toHaveBeenCalledWith('convertEnquiry', {
      enquiry_id: 'e1',
      customer_id: 'c1',
      quotation: false,
    });
    expect(screen.getByRole('status').textContent).toContain('/customers/profile?id=c1');
  });

  it('waits for a customer to be picked when the role may not add one', () => {
    mocks.denied.add('customers:create');
    show();
    expect(screen.queryByRole('radio', { name: /Add Mona/ })).toBeNull();
    expect(screen.getByRole<HTMLButtonElement>('button', { name: 'Continue' }).disabled).toBe(true);
  });
});
