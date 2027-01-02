// @vitest-environment happy-dom
import type { ReactNode } from 'react';
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';
import type { WorkflowSummary } from '../lib/workflowApi';

const mocks = vi.hoisted(() => ({
  invalidate: vi.fn(),
  getWorkflow: vi.fn(),
  createWorkflow: vi.fn(),
  setWorkflowEnabled: vi.fn(),
  rows: [
    {
      id: 'w1',
      name: 'First Flow',
      trigger: 'manual',
      enabled: false,
      status: 'draft',
      updatedAt: '2026-01-01T00:00:00Z',
      canChange: true,
    },
    {
      id: 'w2',
      name: 'Second Flow',
      trigger: 'manual',
      enabled: false,
      status: 'draft',
      updatedAt: '2026-01-01T00:00:00Z',
      canChange: true,
    },
  ] as WorkflowSummary[],
}));

vi.mock('@erp-platform/api/useErpResource', () => ({
  invalidateErpResources: mocks.invalidate,
  useErpResource: (key: string | null) => ({
    data:
      key === 'workflow:documents'
        ? mocks.rows
        : key === 'workflow:documents:waiting'
          ? []
          : undefined,
    error: null,
    errorStatus: null,
    loading: false,
    reload: vi.fn(),
    updatedAt: null,
  }),
}));
vi.mock('../lib/workflowApi', async (importOriginal) => ({
  ...(await importOriginal<typeof import('../lib/workflowApi')>()),
  getWorkflow: mocks.getWorkflow,
  createWorkflow: mocks.createWorkflow,
  setWorkflowEnabled: mocks.setWorkflowEnabled,
}));
vi.mock('@erp/hooks/useErpSession', () => ({
  useErpCan: () => () => true,
  useErpSession: () => ({ status: 'idle', epoch: 0 }),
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
vi.mock('@linearbits/sdk/ui', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@linearbits/sdk/ui')>()),
  useToast: () => ({ push: vi.fn() }),
}));

import WorkflowListPage from './WorkflowListPage';

afterEach(() => {
  cleanup();
  mocks.invalidate.mockClear();
  mocks.getWorkflow.mockReset();
  mocks.createWorkflow.mockReset();
  mocks.setWorkflowEnabled.mockReset();
});

describe('WorkflowListPage duplicate lock and partial bulk invalidation', () => {
  it('guards duplicate against double-clicks and invalidates list on partial bulkToggle failure', async () => {
    let resolveGet!: (v: unknown) => void;
    mocks.getWorkflow.mockImplementationOnce(
      () =>
        new Promise((resolve) => {
          resolveGet = resolve;
        }),
    );
    mocks.createWorkflow.mockResolvedValue({ id: 'w-copy', name: 'First Flow (Copy)' });

    render(
      <MemoryRouter initialEntries={['/erp/workflow']}>
        <WorkflowListPage />
      </MemoryRouter>,
    );

    fireEvent.click(screen.getByRole('button', { name: 'More actions for First Flow' }));
    fireEvent.click(screen.getByRole('button', { name: 'Duplicate' }));
    fireEvent.click(screen.getByRole('button', { name: 'More actions for Second Flow' }));
    fireEvent.click(screen.getByRole('button', { name: 'Duplicate' }));
    expect(mocks.getWorkflow).toHaveBeenCalledTimes(1);
    resolveGet({ id: 'w1', name: 'First Flow', nodes: [], edges: [], tags: [] });
    await waitFor(() => expect(mocks.createWorkflow).toHaveBeenCalledTimes(1));

    mocks.invalidate.mockClear();
    mocks.setWorkflowEnabled
      .mockResolvedValueOnce(undefined)
      .mockRejectedValueOnce(new Error('partial failure'));
    for (const cb of screen.getAllByRole('checkbox')) {
      fireEvent.click(cb);
    }
    fireEvent.click(screen.getByRole('button', { name: 'Turn on' }));
    await waitFor(() => expect(mocks.setWorkflowEnabled).toHaveBeenCalledTimes(2));
    expect(mocks.invalidate).toHaveBeenCalledWith('workflow:documents');
  });
});
