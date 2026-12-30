// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { addDays, localIsoDay } from '@erp/kit/days';
import EnquiryPage from './EnquiryPage';

const state = vi.hoisted(() => ({
  denied: new Set<string>(),
  call: vi.fn(),
  row: {} as Record<string, unknown>,
  reload: vi.fn(),
}));
vi.mock('@erp-platform/api/client', () => ({
  callErpFunction: state.call,
  getEntity: vi.fn(),
  fetchEntitiesById: vi.fn(),
}));
vi.mock('@erp-platform/api/useErpResource', () => ({
  invalidateErpResources: vi.fn(),
  useErpResource: (key: string | null) => ({
    data: key?.startsWith('entity:CustomerEnquiry:record:') ? state.row : undefined,
    loading: false,
    error: null,
    reload: state.reload,
  }),
}));
vi.mock('@erp/hooks/useErpActionContext', () => ({ useActionAvailable: () => () => true }));
vi.mock('@erp/hooks/useErpSession', () => ({
  useErpCan: () => (permission: string) => !state.denied.has(permission),
  useErpCurrency: () => 'USD',
}));
vi.mock('@erp/components/RecordAutomationBar', () => ({ RecordAutomationBar: () => null }));
vi.mock('@erp/components/ErpPage', () => ({
  ErpPage: ({ children, actions }: { children: React.ReactNode; actions?: React.ReactNode }) => (
    <main>
      {actions}
      {children}
    </main>
  ),
}));

function show(row: Record<string, unknown> = {}) {
  state.row = { id: 'e1', title: 'Chairs', person_name: 'Mona', status: 'new', ...row };
  state.call.mockResolvedValue({});
  render(
    <MemoryRouter initialEntries={['/erp/customers/enquiry?id=e1']}>
      <EnquiryPage />
    </MemoryRouter>,
  );
}

afterEach(() => {
  cleanup();
  state.denied.clear();
  vi.clearAllMocks();
});

describe('Enquiry details', () => {
  it('reschedules an overdue follow-up without retyping the next step', async () => {
    show({ next_step: 'Send prices', next_step_on: addDays(localIsoDay(), -1) });
    expect(screen.getByText('Overdue')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Reschedule follow-up' }));
    fireEvent.click(screen.getByRole('button', { name: 'Tomorrow' }));
    fireEvent.click(screen.getByRole('button', { name: 'Save next step' }));
    await waitFor(() =>
      expect(state.call).toHaveBeenCalledWith('finishFollowUp', {
        kind: 'enquiry',
        id: 'e1',
        next_step: 'Send prices',
        next_step_on: addDays(localIsoDay(), 1),
      }),
    );
  });

  it('uses the lifecycle action to reopen a closed enquiry', async () => {
    show({ status: 'lost' });
    expect(screen.queryByRole('button', { name: 'Plan follow-up' })).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: 'Reopen enquiry' }));
    fireEvent.click(screen.getByRole('button', { name: 'Open again' }));
    await waitFor(() =>
      expect(state.call).toHaveBeenCalledWith('settleEnquiry', {
        enquiry_id: 'e1',
        outcome: 'open',
      }),
    );
  });

  it('hides changes and document links when permissions are missing', () => {
    ['customerenquiry:edit', 'customers:view', 'quotations:view'].forEach((permission) =>
      state.denied.add(permission),
    );
    show({ customer_id: 'c1', quotation_id: 'q1' });
    expect(screen.queryByRole('button', { name: 'Close enquiry' })).toBeNull();
    expect(screen.queryByRole('button', { name: 'Plan follow-up' })).toBeNull();
    expect(screen.queryByRole('link', { name: 'Open the customer' })).toBeNull();
    expect(screen.queryByRole('link', { name: 'Open the quotation' })).toBeNull();
  });
});
