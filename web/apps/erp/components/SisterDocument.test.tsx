// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';

const mocks = vi.hoisted(() => ({
  answer: undefined as unknown,
  companies: [{ id: 'c1' }, { id: 'c2' }] as readonly object[],
  asked: [] as (string | null)[],
  call: vi.fn(async (_fn: string, _args: Record<string, unknown>): Promise<unknown> => ({})),
  toast: vi.fn(),
}));

vi.mock('@erp-platform/api/useErpResource', () => ({
  invalidateErpResources: () => undefined,
  useErpResource: (key: string | null) => {
    mocks.asked.push(key);
    return {
      data: key ? mocks.answer : undefined,
      error: null,
      loading: false,
      reload: () => undefined,
    };
  },
}));
vi.mock('@erp-platform/api/client', () => ({ callErpFunction: mocks.call }));
vi.mock('@linearbits/sdk/ui', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@linearbits/sdk/ui')>()),
  useToast: () => ({ push: mocks.toast }),
}));
vi.mock('@erp/hooks/useErpSession', () => ({
  useErpCan: () => () => true,
  useErpSession: () => ({ status: 'ready', selection: { tenantId: 't1', companyId: 'c1' } }),
  useErpBootstrap: () => ({
    data: { companies: mocks.companies, enabledModules: new Set(['accounting']) },
  }),
}));

import { SisterDocument } from './SisterDocument';

const show = (answer: unknown, credit = false) => {
  mocks.answer = answer;
  return render(
    <MemoryRouter>
      <SisterDocument id="i1" credit={credit} />
    </MemoryRouter>,
  );
};
const doc = {
  sister: true,
  known: true,
  name: 'North Co',
  state: 'no_bill',
  company_id: 'c2',
  other: null,
  can_draft: true,
  sells_goods: true,
};
const bill = {
  id: 'b1',
  number: 'BILL-1',
  type: 'purchase',
  status: 'draft',
  date: '2026-12-01',
  currency: 'EUR',
  total: 90,
};

afterEach(() => {
  cleanup();
  vi.clearAllMocks();
  mocks.asked = [];
  mocks.companies = [{ id: 'c1' }, { id: 'c2' }];
});

describe('SisterDocument', () => {
  it('asks nothing in a workspace with one company', () => {
    mocks.companies = [{ id: 'c1' }];
    const { container } = show(doc);
    expect(container.textContent).toBe('');
    expect(mocks.asked).toEqual([null]);
  });

  it('shows nothing for a document with anyone else', () => {
    const { container } = show({ sister: false, known: false, can_draft: false });
    expect(container.textContent).toBe('');
  });

  it('drafts the bill in the other company', async () => {
    mocks.call.mockResolvedValue({
      company_id: 'c2',
      name: 'North Co',
      bill,
      already_there: true,
      differs: true,
    });
    show(doc);
    expect(screen.getByText(/received there first/)).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Draft the bill in North Co' }));
    await waitFor(() =>
      expect(mocks.call).toHaveBeenCalledWith('draftSisterBill', { invoice_id: 'i1' }),
    );
    await waitFor(() =>
      expect(mocks.toast).toHaveBeenCalledWith(
        'North Co already had it. The two are linked now. Its total is €90.00: check the two.',
        'success',
      ),
    );
  });

  it('keeps the reason a refused draft gives', async () => {
    mocks.call.mockRejectedValue(new Error('Issue the invoice first.'));
    show(doc, true);
    fireEvent.click(screen.getByRole('button', { name: 'Draft the supplier credit in North Co' }));
    expect((await screen.findByRole('alert')).textContent).toBe('Issue the invoice first.');
  });

  it('opens the other document in its own company', () => {
    show({ ...doc, state: 'draft_bill', other: bill, can_draft: false });
    expect(screen.getByRole('link', { name: 'Open it in North Co' }).getAttribute('href')).toBe(
      '/erp/finance/bills?record=b1&tenant=t1&company=c2',
    );
    expect(screen.queryByRole('button', { name: /^Draft/ })).toBeNull();
  });

  it('names nothing to a viewer without a role there', () => {
    show({ sister: true, known: false, can_draft: false, sells_goods: false });
    expect(
      screen.getByText(/another company of your workspace that you have no role in/),
    ).toBeTruthy();
    expect(screen.queryByRole('link')).toBeNull();
  });
});
