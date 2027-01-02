// @vitest-environment happy-dom
import type { ReactNode } from 'react';
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { MemoryRouter, Route, Routes } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';
import type { WorkflowRun } from '../lib/runs';

const mocks = vi.hoisted(() => ({
  invalidate: vi.fn(),
  cancelRun: vi.fn().mockResolvedValue(true),
  run: {
    id: 'run-42',
    workflowId: 'w1',
    workflowName: 'Approval flow',
    status: 'executing',
    error: '',
    mode: 'manual',
    retryOf: '',
    startedAt: '2026-01-01T00:00:00Z',
    endedAt: '',
    createdAt: '2026-01-01T00:00:00Z',
    entityType: '',
    entityId: '',
    entityName: '',
    trigger: 'manual',
    startedBy: '',
    parameters: null,
    dataHidden: '',
    steps: [],
    definition: [],
  } satisfies WorkflowRun,
}));

vi.mock('@erp-platform/api/useErpResource', () => ({
  invalidateErpResources: mocks.invalidate,
  useErpResource: (key: string | null) => ({
    data: key === 'workflow:runs:run:run-42' ? mocks.run : undefined,
    error: null,
    errorStatus: null,
    loading: false,
    reload: vi.fn(),
    updatedAt: null,
  }),
}));
vi.mock('../lib/runs', async (importOriginal) => ({
  ...(await importOriginal<typeof import('../lib/runs')>()),
  cancelRun: mocks.cancelRun,
}));
vi.mock('../components/usePeopleNames', () => ({ usePeopleNames: () => new Map() }));
vi.mock('@erp/hooks/useErpSession', () => ({ useErpCan: () => () => true }));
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

import RunDetailPage from './RunDetailPage';

afterEach(() => {
  cleanup();
  mocks.invalidate.mockClear();
  mocks.cancelRun.mockClear();
});

describe('RunDetailPage cancel invalidation', () => {
  it('invalidates the individual run resource alongside the runs list on cancel', async () => {
    render(
      <MemoryRouter initialEntries={['/erp/workflow/runs/run-42']}>
        <Routes>
          <Route path="/erp/workflow/runs/:runId" element={<RunDetailPage />} />
        </Routes>
      </MemoryRouter>,
    );
    fireEvent.click(screen.getByRole('button', { name: 'Cancel run' }));
    const confirm = await screen.findByRole('alertdialog', { name: 'Cancel this run?' });
    fireEvent.click(
      confirm.querySelector('button[class*="danger"]') ??
        screen.getAllByRole('button', { name: 'Cancel run' })[1]!,
    );
    await waitFor(() => expect(mocks.cancelRun).toHaveBeenCalledWith('run-42'));
    expect(mocks.invalidate).toHaveBeenCalledWith('workflow:runs:');
    expect(mocks.invalidate).toHaveBeenCalledWith('workflow:runs:run:run-42');
  });
});
