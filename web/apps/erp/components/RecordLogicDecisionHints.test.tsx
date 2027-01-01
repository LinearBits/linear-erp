/**
 * @vitest-environment happy-dom
 */
import { cleanup, render, screen } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { RecordLogicDecisionHints } from './RecordLogicDecisionHints';

const mocks = vi.hoisted(() => ({ may: true }));
vi.mock('@erp/hooks/useErpSession', () => ({
  useErpCan: () => (permission: string) => permission === 'workflowlogic:view' && mocks.may,
}));

beforeEach(() => {
  mocks.may = true;
});
afterEach(cleanup);

const decided = (...decisions: readonly object[]) => ({
  id: 'so-1',
  raw_payload: { logic_applied: { decisions } },
});
const CREDIT = {
  key: 'sales.credit_check',
  source: 'company_published',
  revision: 4,
  outcome: 'manager_required',
};
const show = (record: object) =>
  render(
    <MemoryRouter>
      <RecordLogicDecisionHints record={record} entity="SalesOrder" />
    </MemoryRouter>,
  );

describe('RecordLogicDecisionHints', () => {
  it('draws nothing for a record no rule decided', () => {
    expect(show({ id: '1', name: 'Plain' }).container.firstChild).toBeNull();
  });

  it('names each rule by its title, what it answered and whose version, and links to it', () => {
    show(decided(CREDIT));
    const link = screen.getByRole('link', {
      name: 'Sales credit check · Needs a manager · version 4',
    });
    expect(link.getAttribute('href')).toBe('/erp/workflow/logic-studio?rule=sales.credit_check');
    expect(link.getAttribute('title')).toBe(
      'Decided by your version 4 — click to view logic flow',
    );
  });

  it('names a rule of the company’s own by the moment it stands at', () => {
    show(decided({ key: 'record.salesorder.create', source: 'company', revision: 2, outcome: '' }));
    expect(screen.getByRole('link').textContent).toBe(
      'Your rule for when a sales order is created· version 2',
    );
  });

  it('shows none of it to a person who may not see rules', () => {
    mocks.may = false;
    expect(show(decided(CREDIT)).container.firstChild).toBeNull();
  });
});
