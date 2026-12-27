/**
 * @vitest-environment happy-dom
 */
import { cleanup, fireEvent, render, screen, within } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { callErpFunction, erpRequest } from '@erp-platform/api/client';
import { ErpApiError } from '@erp-platform/api/http';
import { connectErpWorkspace, resetErpSessionForTests } from '@erp-platform/api/session';
import { resetErpResourcesForTests } from '@erp-platform/api/useErpResource';
import { EntityAutomationsSheet, runEntityWorkflow } from './EntityAutomations';

vi.mock('@erp-platform/api/client', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@erp-platform/api/client')>()),
  erpRequest: vi.fn(),
  callErpFunction: vi.fn(),
  fetchErpBootstrap: vi.fn(async () => ({
    enabledModules: new Set<string>(),
    companies: [],
    permissions: null,
    role: undefined,
  })),
}));

beforeEach(() => {
  resetErpSessionForTests();
  resetErpResourcesForTests();
});

afterEach(() => {
  cleanup();
  resetErpSessionForTests();
});

describe('EntityAutomationsSheet', () => {
  it('asks the server for the runs about the open record', async () => {
    vi.mocked(erpRequest).mockImplementation((async (path: string) =>
      path.endsWith('/executions')
        ? { executions: [{ id: 'run-12345678', status: 'error', error: 'Step failed' }] }
        : {}) as typeof erpRequest);
    connectErpWorkspace({ tenantId: 't-1' }, 'pad-1');
    render(
      <MemoryRouter>
        <EntityAutomationsSheet open entity="SalesOrder" recordId="o1" onClose={() => {}} />
      </MemoryRouter>,
    );
    expect(await screen.findByText('Step failed')).toBeTruthy();
    expect(erpRequest).toHaveBeenCalledWith(
      '/api/v1/workflow/tenants/t-1/executions',
      expect.objectContaining({ query: { entityType: 'SalesOrder', entityId: 'o1', size: 12 } }),
    );
  });

  it('lists the rules that decided the record, named and linked to the version that ran', async () => {
    vi.mocked(erpRequest).mockImplementation((async (path: string) =>
      path.endsWith('/logic/catalog')
        ? {
            entries: [
              {
                key: 'sales.credit_check',
                title: 'Credit check',
                module: 'sales',
              },
            ],
          }
        : {}) as typeof erpRequest);
    connectErpWorkspace({ tenantId: 't-1' }, 'pad-1');
    render(
      <MemoryRouter>
        <EntityAutomationsSheet
          open
          entity="SalesOrder"
          recordId="o1"
          record={{
            id: 'o1',
            raw_payload: JSON.stringify({
              logic_applied: [
                {
                  key: 'sales.credit_check',
                  source: 'company',
                  revision: 4,
                  outcome: 'approved',
                },
                {
                  key: 'pricing.resolve',
                  source: 'tenant',
                  outcome: 'price_list',
                },
              ],
            }),
          }}
          onClose={() => {}}
        />
      </MemoryRouter>,
    );
    const section = screen.getByRole('region', {
      name: 'Decisions on this record',
    });
    expect(section.textContent).toContain('Decided by rules (2)');
    expect(await within(section).findByText('Credit check')).toBeTruthy();
    expect(section.textContent).toContain('Company rule v4');
    expect(section.textContent).toContain('Workspace rule');
    const links = Array.from(section.querySelectorAll('a')).map((a) => a.getAttribute('href'));
    expect(links).toEqual([
      '/erp/workflow/logic-studio?rule=sales.credit_check&tab=revisions',
      '/erp/workflow/logic-studio?rule=pricing.resolve',
    ]);
  });

  it('says when no published rule decided the record', () => {
    vi.mocked(erpRequest).mockImplementation((async () => ({})) as typeof erpRequest);
    connectErpWorkspace({ tenantId: 't-1' }, 'pad-1');
    render(
      <MemoryRouter>
        <EntityAutomationsSheet open entity="SalesOrder" record={{ id: 'o1' }} onClose={() => {}} />
      </MemoryRouter>,
    );
    expect(screen.getByRole('region', { name: 'Decisions on this record' }).textContent).toContain(
      'the built-in defaults applied',
    );
  });

  it('shows a failed runs load as an error with a retry, not as no runs', async () => {
    let failing = true;
    vi.mocked(erpRequest).mockImplementation((async (path: string) => {
      if (!path.endsWith('/executions')) return {};
      if (failing) throw new Error('Workflow service unavailable');
      return {
        executions: [{ id: 'run-87654321', status: 'completed', workflowName: 'Notify the buyer' }],
      };
    }) as typeof erpRequest);
    connectErpWorkspace({ tenantId: 't-1' }, 'pad-1');
    render(
      <MemoryRouter>
        <EntityAutomationsSheet open entity="SalesOrder" recordId="o1" onClose={() => {}} />
      </MemoryRouter>,
    );
    expect(await screen.findByText('Could not load recent runs')).toBeTruthy();
    expect(screen.getByText('Workflow service unavailable')).toBeTruthy();
    expect(screen.queryByText('No recent runs recorded for this view.')).toBeNull();
    failing = false;
    fireEvent.click(screen.getByRole('button', { name: 'Try again' }));
    expect(await screen.findByText('Notify the buyer')).toBeTruthy();
    expect(screen.queryByText('Could not load recent runs')).toBeNull();
  });

  it('shows failed workflow and rule loads as errors, not as none linked', async () => {
    vi.mocked(erpRequest).mockImplementation((async (path: string) => {
      if (path.endsWith('/executions')) return { executions: [] };
      throw new Error('Workflow service unavailable');
    }) as typeof erpRequest);
    connectErpWorkspace({ tenantId: 't-1' }, 'pad-1');
    render(
      <MemoryRouter>
        <EntityAutomationsSheet open entity="SalesOrder" recordId="o1" onClose={() => {}} />
      </MemoryRouter>,
    );
    expect(await screen.findByText('Could not load linked workflows')).toBeTruthy();
    expect(await screen.findByText('Could not load business rules')).toBeTruthy();
    expect(screen.queryByText('No workflows for sales orders yet')).toBeNull();
    expect(screen.queryByText('No business rules for sales orders.')).toBeNull();
  });

  it('shows loading, not "none", until the lists arrive', async () => {
    vi.mocked(erpRequest).mockImplementation((() => new Promise(() => {})) as typeof erpRequest);
    connectErpWorkspace({ tenantId: 't-1' }, 'pad-1');
    render(
      <MemoryRouter>
        <EntityAutomationsSheet open entity="SalesOrder" recordId="o1" onClose={() => {}} />
      </MemoryRouter>,
    );
    expect(await screen.findByRole('status', { name: 'Loading linked workflows' })).toBeTruthy();
    expect(screen.getByRole('status', { name: 'Loading business rules' })).toBeTruthy();
    expect(screen.getByRole('status', { name: 'Loading recent runs' })).toBeTruthy();
    expect(screen.queryByText(/^No (workflows|business|recent)/)).toBeNull();
  });

  it('says the role cannot see the lists the server refuses', async () => {
    vi.mocked(erpRequest).mockRejectedValue(new ErpApiError('forbidden', 403));
    connectErpWorkspace({ tenantId: 't-1' }, 'pad-1');
    render(
      <MemoryRouter>
        <EntityAutomationsSheet open entity="SalesOrder" recordId="o1" onClose={() => {}} />
      </MemoryRouter>,
    );
    expect(await screen.findByText('Your role cannot see linked workflows')).toBeTruthy();
    expect(screen.getByText('Your role cannot see business rules')).toBeTruthy();
    expect(screen.queryByText(/^No (workflows|business|recent)/)).toBeNull();
  });

  it('runs a workflow with the tenant and company the server validates', async () => {
    vi.mocked(callErpFunction).mockResolvedValue({ ExecutionID: 'x1', Queued: true });
    connectErpWorkspace({ tenantId: 't-1', companyId: 'c-1' }, 'pad-1');
    await runEntityWorkflow('wf-1', 'SalesOrder', 'o1', 'c-server');
    expect(callErpFunction).toHaveBeenCalledWith('executeWorkflow', {
      tenant_id: 't-1',
      company_id: 'c-1',
      workflow_id: 'wf-1',
      entity_type: 'SalesOrder',
      entity_id: 'o1',
    });
  });

  it("falls back to the server's company when the session names none", async () => {
    vi.mocked(callErpFunction).mockResolvedValue({ Queued: true });
    connectErpWorkspace({ tenantId: 't-1' }, 'pad-1');
    await runEntityWorkflow('wf-1', 'SalesOrder', undefined, 'c-server');
    expect(callErpFunction).toHaveBeenLastCalledWith('executeWorkflow', {
      tenant_id: 't-1',
      company_id: 'c-server',
      workflow_id: 'wf-1',
      entity_type: 'SalesOrder',
    });
  });

  it('reports a run the server did not queue instead of success', async () => {
    vi.mocked(callErpFunction).mockResolvedValue({
      Queued: false,
      Errors: ['workflow is disabled'],
    });
    connectErpWorkspace({ tenantId: 't-1', companyId: 'c-1' }, 'pad-1');
    await expect(runEntityWorkflow('wf-1', 'SalesOrder', 'o1', undefined)).rejects.toThrow(
      'workflow is disabled',
    );
  });
});
