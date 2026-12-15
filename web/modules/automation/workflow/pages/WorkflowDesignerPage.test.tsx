// @vitest-environment happy-dom
import type { ReactNode } from 'react';
import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { MemoryRouter, Route, Routes } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { ErpApiError } from '@erp-platform/api/http';

const mocks = vi.hoisted(() => ({ getWorkflow: vi.fn() }));

vi.mock('../lib/workflowApi', async (importOriginal) => ({
  ...(await importOriginal<typeof import('../lib/workflowApi')>()),
  getWorkflow: mocks.getWorkflow,
}));
vi.mock('@/styles/ensureWorkspaceCss', () => ({ ensureReactFlowCssLoaded: async () => undefined }));
vi.mock('@erp/hooks/useErpSession', () => ({
  useErpSession: () => ({ status: 'ready', epoch: 1, selection: {} }),
}));
vi.mock('../designer/WorkflowDesigner', () => ({
  WorkflowDesigner: ({ doc }: { readonly doc: { readonly name: string } }) => (
    <p>{`Designer for ${doc.name}`}</p>
  ),
}));
vi.mock('@erp/components/ErpPage', () => ({
  ErpPage: ({ title, children }: { readonly title: string; readonly children: ReactNode }) => (
    <section aria-label={title}>{children}</section>
  ),
}));

import WorkflowDesignerPage from './WorkflowDesignerPage';

const DOC = {
  id: 'w1',
  name: 'Invoice reminders',
  enabled: false,
  updatedAt: '2026-11-30T09:00:00.000000Z',
  canChange: true,
  issues: [],
  nodes: [],
  edges: [],
};

function renderPage() {
  render(
    <MemoryRouter initialEntries={['/erp/workflow/canvas/w1']}>
      <Routes>
        <Route path="/erp/workflow/canvas/:workflowId" element={<WorkflowDesignerPage />} />
      </Routes>
    </MemoryRouter>,
  );
}

afterEach(() => {
  cleanup();
  mocks.getWorkflow.mockReset();
});

describe('WorkflowDesignerPage', () => {
  it('reads the workflow fresh and hands it to the designer', async () => {
    mocks.getWorkflow.mockResolvedValue(DOC);
    renderPage();
    expect(screen.getByRole('status', { name: 'Loading the workflow' })).toBeTruthy();
    expect(await screen.findByText('Designer for Invoice reminders')).toBeTruthy();
    expect(mocks.getWorkflow).toHaveBeenCalledWith('w1', expect.any(AbortSignal));
  });

  it('says when the workflow does not exist', async () => {
    mocks.getWorkflow.mockRejectedValue(new ErpApiError('Not found', 404));
    renderPage();
    expect(await screen.findByText('This workflow does not exist')).toBeTruthy();
    expect(screen.getByRole('link', { name: 'Back to workflows' })).toBeTruthy();
  });

  it('retries a failed read', async () => {
    mocks.getWorkflow.mockRejectedValueOnce(new ErpApiError('Offline', 503));
    mocks.getWorkflow.mockResolvedValueOnce(DOC);
    renderPage();
    const alert = await screen.findByRole('alert');
    expect(alert.textContent).toContain('The workflow could not be opened');
    fireEvent.click(within(alert).getByRole('button', { name: 'Try again' }));
    await waitFor(() => expect(screen.getByText('Designer for Invoice reminders')).toBeTruthy());
    expect(mocks.getWorkflow).toHaveBeenCalledTimes(2);
  });
});
