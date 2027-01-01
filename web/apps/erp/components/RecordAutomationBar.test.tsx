/**
 * @vitest-environment happy-dom
 */
import { cleanup, fireEvent, render, screen, within } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { erpRequest, listEntities } from '@erp-platform/api/client';
import { connectErpWorkspace, resetErpSessionForTests } from '@erp-platform/api/session';
import { resetErpResourcesForTests } from '@erp-platform/api/useErpResource';
import { RecordAutomationBar } from './RecordAutomationBar';

const mocks = vi.hoisted(() => ({ may: new Set<string>() }));
vi.mock('@erp/hooks/useErpSession', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@erp/hooks/useErpSession')>()),
  useErpCan: () => (permission: string) => mocks.may.has(permission),
  useErpCompanyId: () => 'c-1',
}));
vi.mock('@erp-platform/api/client', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@erp-platform/api/client')>()),
  erpRequest: vi.fn(async () => ({})),
  listEntities: vi.fn(async () => ({ items: [], total: 0 })),
}));

const ORDER = {
  id: 'o1',
  raw_payload: {
    logic_applied: {
      decisions: [
        {
          key: 'sales.discount_approval',
          source: 'company_published',
          revision: 3,
          outcome: 'manager_required',
        },
      ],
    },
  },
};

const show = (props: Partial<Parameters<typeof RecordAutomationBar>[0]> = {}) =>
  render(
    <MemoryRouter>
      <RecordAutomationBar entity="SalesOrder" record={ORDER} recordLabel="SO-7" {...props} />
    </MemoryRouter>,
  );

beforeEach(() => {
  resetErpSessionForTests();
  resetErpResourcesForTests();
  connectErpWorkspace({ tenantId: 't-1' }, 'pad-1');
  mocks.may = new Set(['workflowlogic:view', 'workflows:view']);
  vi.mocked(erpRequest).mockClear();
  vi.mocked(listEntities).mockClear();
});
afterEach(() => {
  cleanup();
  resetErpSessionForTests();
});

describe('RecordAutomationBar', () => {
  it('says which rules decided the record, in words and with a link, without asking the server', () => {
    show();
    const link = screen.getByRole('link', {
      name: 'Sales discount approval · Needs a manager · version 3',
    });
    expect(link.getAttribute('href')).toBe(
      '/erp/workflow/logic-studio?rule=sales.discount_approval',
    );
    expect(erpRequest).not.toHaveBeenCalled();
    expect(listEntities).not.toHaveBeenCalled();
  });

  it('reads what acts on the record when it is opened, and hands the focus back', async () => {
    show();
    const button = screen.getByRole('button', { name: 'Automations' });
    button.focus();
    fireEvent.click(button);
    const dialog = await screen.findByRole('dialog', { name: 'Automations · SO-7' });
    expect(dialog).toBeTruthy();
    expect(erpRequest).toHaveBeenCalledWith(
      '/api/v1/workflow/tenants/t-1/logic-executions',
      expect.objectContaining({ query: { entityType: 'SalesOrder', entityId: 'o1', limit: 50 } }),
    );
    fireEvent.click(within(dialog).getByRole('button', { name: 'Close dialog' }));
    expect(screen.queryByRole('dialog')).toBeNull();
    expect(document.activeElement).toBe(button);
  });

  it('stands for the whole type without a record', async () => {
    show({ record: undefined, recordLabel: undefined });
    fireEvent.click(screen.getByRole('button', { name: 'Automations' }));
    expect(await screen.findByRole('dialog', { name: 'Automations · Sales orders' })).toBeTruthy();
    const asked = vi.mocked(erpRequest).mock.calls.map(([path]) => path);
    expect(asked.some((path) => path.endsWith('/logic-executions'))).toBe(false);
  });

  it('draws nothing for a person who may see neither rules nor workflows', () => {
    mocks.may = new Set(['sales_orders:view', 'approval_chains:view']);
    const { container } = show();
    expect(container.innerHTML).toBe('');
    expect(erpRequest).not.toHaveBeenCalled();
  });

  it('keeps the rules to itself for a person who may see only workflows', () => {
    mocks.may = new Set(['workflows:view']);
    show();
    expect(screen.queryByRole('link')).toBeNull();
    expect(screen.getByRole('button', { name: 'Automations' })).toBeTruthy();
  });
});
