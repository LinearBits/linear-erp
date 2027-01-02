// @vitest-environment happy-dom
import type { ReactNode } from 'react';
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { resetErpResourcesForTests } from '@erp-platform/api/useErpResource';
import { connectErpWorkspace, resetErpSessionForTests } from '@erp-platform/api/session';
import EdgeFunctionsPage from './EdgeFunctionsPage';

const api = vi.hoisted(() => ({
  list: vi.fn(),
  update: vi.fn(),
  req: vi.fn(),
  call: vi.fn(),
  toast: vi.fn(),
}));

vi.mock('@linearbits/sdk/ui', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@linearbits/sdk/ui')>()),
  useToast: () => ({ push: api.toast }),
}));
vi.mock('@erp/components/ErpPage', () => ({
  ErpPage: ({
    title,
    actions,
    children,
  }: {
    readonly title: string;
    readonly actions?: ReactNode;
    readonly children: ReactNode;
  }) => (
    <section aria-label={title}>
      <div>{actions}</div>
      {children}
    </section>
  ),
}));
vi.mock('@erp/hooks/useErpSession', () => ({
  useErpSession: () => ({
    status: 'ready',
    selection: { tenantId: 't1', companyId: 'c1' },
  }),
  useErpCan: () => () => true,
}));
vi.mock('@erp/hooks/automationSync', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@erp/hooks/automationSync')>()),
  useAutomationChangeSync: () => undefined,
  broadcastAutomationChange: () => undefined,
}));
vi.mock('@erp-platform/api/client', () => ({
  listEntities: (...args: unknown[]) => api.list(...args) as Promise<unknown>,
  createEntity: vi.fn(),
  updateEntity: (...args: unknown[]) => api.update(...args) as Promise<unknown>,
  deleteEntity: vi.fn(),
  erpRequest: (...args: unknown[]) => api.req(...args) as Promise<unknown>,
  callErpFunction: (...args: unknown[]) => api.call(...args) as Promise<unknown>,
}));

afterEach(() => {
  cleanup();
  resetErpResourcesForTests();
  resetErpSessionForTests();
  api.list.mockReset();
  api.update.mockReset();
  api.req.mockReset();
  api.call.mockReset();
  api.toast.mockReset();
});

beforeEach(() => {
  connectErpWorkspace(
    {
      tenantId: 't1',
      companyId: 'c1',
    },
    'u1',
  );
  api.list.mockResolvedValue({
    items: [
      {
        id: 'fn-1',
        name: 'calc-tax',
        description: 'Tax',
        script_body: 'function handle() { return 1; }',
        active: true,
        updated_at: '2026-01-01T00:00:00Z',
      },
    ],
    total: 1,
    page: 1,
    size: 100,
  });
  api.req.mockImplementation((_path: string, opts?: { query?: { kind?: string; id?: string } }) => {
    if (opts?.query?.kind === 'edge_function' && opts?.query?.id === 'calc-tax') {
      return Promise.resolve({
        workflows: [
          { workflowId: 'wf-1', name: 'Live Checkout', enabled: true, inPublished: true },
        ],
      });
    }
    return Promise.resolve({ workflows: [] });
  });
});

describe('EdgeFunctionsPage rename/unpublish guard and saving lock', () => {
  it('queries dependencies against baseline.name and warns when renaming/disabling a live function, while locking controls while saving', async () => {
    render(
      <MemoryRouter>
        <EdgeFunctionsPage />
      </MemoryRouter>,
    );
    const list = await screen.findByRole('list', { name: 'Functions' });
    fireEvent.click(list.querySelector('button')!);

    await waitFor(() =>
      expect(api.req).toHaveBeenCalledWith(
        expect.stringContaining('/dependencies'),
        expect.objectContaining({ query: { kind: 'edge_function', id: 'calc-tax' } }),
      ),
    );

    const nameInput = screen.getByLabelText(/Function name/) as HTMLInputElement;
    fireEvent.change(nameInput, { target: { value: 'calc-tax-renamed' } });
    fireEvent.click(screen.getByRole('button', { name: 'Save function' }));

    expect(await screen.findByText(/Rename calc-tax\?/)).toBeTruthy();
    expect(api.update).not.toHaveBeenCalled();

    let resolveSave!: (v: unknown) => void;
    api.update.mockImplementationOnce(
      () =>
        new Promise((resolve) => {
          resolveSave = resolve;
        }),
    );
    fireEvent.click(screen.getByRole('button', { name: 'Rename anyway' }));
    await waitFor(() => expect(api.update).toHaveBeenCalledTimes(1));

    expect((screen.getByRole('button', { name: 'Clone' }) as HTMLButtonElement).disabled).toBe(
      true,
    );
    expect((screen.getByRole('button', { name: 'Delete' }) as HTMLButtonElement).disabled).toBe(
      true,
    );
    expect(
      (screen.getByRole('button', { name: /Browse .* starters/ }) as HTMLButtonElement).disabled,
    ).toBe(true);
    expect(nameInput.disabled).toBe(true);

    resolveSave({
      id: 'fn-1',
      name: 'calc-tax-renamed',
      active: true,
      updated_at: '2026-01-01T00:01:00Z',
    });
    await waitFor(() => expect(nameInput.disabled).toBe(false));
  });
});
