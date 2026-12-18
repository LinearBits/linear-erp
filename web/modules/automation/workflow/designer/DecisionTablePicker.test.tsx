// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';
import type { CompanyDecisionTableSummary } from '../lib/logicStudio';

const mocks = vi.hoisted(() => ({
  tables: undefined as readonly CompanyDecisionTableSummary[] | undefined,
  error: null as string | null,
  toast: vi.fn(),
}));

vi.mock('@erp-platform/api/useErpResource', () => ({
  useErpResource: () => ({
    data: mocks.tables,
    error: mocks.error,
    errorStatus: null,
    loading: false,
    reload: vi.fn(),
    updatedAt: null,
  }),
}));

vi.mock('@linearbits/sdk/ui', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@linearbits/sdk/ui')>()),
  useToast: () => ({ push: mocks.toast }),
}));

import { DecisionTablePicker } from './DecisionTablePicker';

const CUSTOM_DRAFT: CompanyDecisionTableSummary = {
  id: 'dt-custom-1',
  logicKey: 'custom.shipping_tier',
  name: 'Shipping tier',
  description: 'Pick carrier by weight',
  draftStatus: 'draft',
  published: false,
  hasUnpublishedChanges: true,
  isCustom: true,
  publishedRevisionId: '',
  version: 1,
  inputs: [
    { field: 'weight_kg', name: 'Weight' },
    { field: 'zone', name: 'Zone' },
  ],
  outputs: [{ field: 'carrier', name: 'Carrier' }],
  updatedAt: '2026-12-16T00:00:00Z',
};

const ERP_PUBLISHED: CompanyDecisionTableSummary = {
  id: 'dt-erp-1',
  logicKey: 'sales.credit_check',
  name: 'Sales credit check',
  description: '',
  draftStatus: 'published',
  published: true,
  hasUnpublishedChanges: false,
  isCustom: false,
  publishedRevisionId: 'rev-1',
  version: 2,
  inputs: [{ field: 'order_total', name: 'Order total' }],
  outputs: [{ field: 'approved', name: 'Approved' }],
  updatedAt: '2026-12-16T00:00:00Z',
};

afterEach(() => {
  cleanup();
  mocks.tables = undefined;
  mocks.error = null;
  mocks.toast.mockReset();
});

describe('DecisionTablePicker', () => {
  it('groups custom vs ERP tables, warns on unpublished drafts, and fills sample input', () => {
    mocks.tables = [CUSTOM_DRAFT, ERP_PUBLISHED];
    const onValue = vi.fn();
    const onFillSample = vi.fn();
    render(
      <MemoryRouter>
        <DecisionTablePicker
          label="Decision table"
          required
          value="dt-custom-1"
          stepId="step_dt"
          onValue={onValue}
          onFillSample={onFillSample}
        />
      </MemoryRouter>,
    );

    expect(screen.getByText('Draft only')).toBeTruthy();
    expect(
      screen.getByText(/Publish in Logic Studio before running this workflow live/),
    ).toBeTruthy();
    expect(screen.getByText(/weight_kg, zone/)).toBeTruthy();
    expect(screen.getByText(/node\["step_dt"\]\.outputs\.output\.carrier/)).toBeTruthy();

    fireEvent.click(screen.getByRole('button', { name: 'Fill input keys' }));
    expect(onFillSample).toHaveBeenCalledWith({ weight_kg: '', zone: '' });
  });

  it('rejects synthetic placeholders and resolved refs', () => {
    mocks.tables = [ERP_PUBLISHED];
    render(
      <MemoryRouter>
        <DecisionTablePicker
          label="Decision table"
          required
          value="platform-default"
          onValue={vi.fn()}
        />
      </MemoryRouter>,
    );
    expect(
      screen.getByText(/Select a stored decision table rather than a template placeholder/),
    ).toBeTruthy();
  });
});
