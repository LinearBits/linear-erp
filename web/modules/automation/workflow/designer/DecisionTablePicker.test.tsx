// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';
import type { CompanyDecisionTableSummary } from '../lib/logicStudio';

const mocks = vi.hoisted(() => ({
  tables: undefined as readonly CompanyDecisionTableSummary[] | undefined,
  error: null as string | null,
  mayEdit: true,
}));

vi.mock('@erp/components/automationAccess', () => ({
  useAutomationAccess: () => ({ rules: mocks.mayEdit, editRules: mocks.mayEdit }),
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

import { DecisionTablePicker } from './DecisionTablePicker';

const SHIPPING: CompanyDecisionTableSummary = {
  id: 'dt-custom-1',
  logicKey: 'custom.shipping_tier',
  name: 'Shipping tier',
  description: 'Picks the carrier by weight.',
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

const CREDIT: CompanyDecisionTableSummary = {
  ...SHIPPING,
  id: 'dt-erp-1',
  logicKey: 'sales.credit_check',
  name: 'Credit check',
  description: '',
  draftStatus: 'published',
  published: true,
  hasUnpublishedChanges: false,
  isCustom: false,
  publishedRevisionId: 'rev-1',
};

const ORDERS: CompanyDecisionTableSummary = {
  ...CREDIT,
  id: 'dt-hook-1',
  logicKey: 'record.salesorder.create',
  name: 'Large orders',
  isCustom: true,
};

function renderPicker(value: string, onValue = vi.fn()) {
  render(
    <MemoryRouter>
      <DecisionTablePicker
        label="Decision table"
        required
        value={value}
        stepId="step_dt"
        onValue={onValue}
      />
    </MemoryRouter>,
  );
  return onValue;
}

const picker = () => screen.getByRole<HTMLInputElement>('combobox', { name: 'Decision table' });
function offered(): string {
  fireEvent.focus(picker());
  return screen
    .queryAllByRole('option')
    .map((option) => option.textContent)
    .join();
}

afterEach(() => {
  cleanup();
  mocks.tables = undefined;
  mocks.error = null;
  mocks.mayEdit = true;
});

describe('DecisionTablePicker', () => {
  it('offers the company’s tables by name, and says what the chosen one looks at and answers', () => {
    mocks.tables = [CREDIT, SHIPPING];
    const onValue = renderPicker('dt-custom-1');
    expect(picker().value).toBe('Shipping tier');
    expect(screen.getByText(/Picks the carrier by weight\. It is not published\./)).toBeTruthy();
    expect(screen.getByText('It looks at: Weight and Zone.')).toBeTruthy();
    expect(screen.getByText(/It answers: Carrier\./)).toBeTruthy();
    expect(screen.getByText(/node\["step_dt"\]\.outputs\.output\.carrier/)).toBeTruthy();
    expect(screen.getByRole('link', { name: 'Open the table' }).getAttribute('href')).toContain(
      'rule=custom.shipping_tier',
    );

    expect(offered()).toMatch(/Shipping tier.*Credit check/);
    expect(screen.getByText('Tables of your own')).toBeTruthy();
    expect(screen.getByText('Standard rules you changed')).toBeTruthy();
    fireEvent.click(screen.getByRole('option', { name: /Credit check/ }));
    expect(onValue).toHaveBeenCalledWith('dt-erp-1');
  });

  it('offers no table of a rule the ERP asks by itself', () => {
    mocks.tables = [SHIPPING, ORDERS];
    renderPicker('dt-hook-1');
    expect(
      screen.getByText(/The ERP asks “Large orders” by itself, so a step cannot\./),
    ).toBeTruthy();
    expect(offered()).toContain('Shipping tier');
    expect(offered()).not.toContain('Large orders');
  });

  it('says so when the step names a table that is only an example, or is gone', () => {
    mocks.tables = [CREDIT];
    renderPicker('platform-default');
    expect(screen.getByText('This step names no table of yours. Choose one.')).toBeTruthy();
    cleanup();
    renderPicker('dt-gone');
    expect(screen.getByText('This table is no longer there. Choose another one.')).toBeTruthy();
  });

  it('shows the way to a first table, to somebody who may add one', () => {
    mocks.tables = [];
    renderPicker('');
    expect(screen.getByRole('link', { name: 'Add a table' }).getAttribute('href')).toContain(
      'new=custom',
    );
    cleanup();
    mocks.mayEdit = false;
    renderPicker('');
    expect(screen.queryByRole('link', { name: 'Add a table' })).toBeNull();
  });

  it('takes a typed id when the tables cannot load', () => {
    mocks.error = 'Forbidden';
    const onValue = renderPicker('');
    fireEvent.change(screen.getByRole('textbox', { name: /Decision table/ }), {
      target: { value: 'dt-custom-1' },
    });
    expect(onValue).toHaveBeenCalledWith('dt-custom-1');
    expect(screen.getByText(/Could not load the decision tables/)).toBeTruthy();
  });
});
