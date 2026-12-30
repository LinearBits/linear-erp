// @vitest-environment happy-dom
import type { ReactNode } from 'react';
import { cleanup, fireEvent, render, screen, within } from '@testing-library/react';
import { MemoryRouter, Route, Routes } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';
import type { SharedWorkflow } from '../lib/sharing';

const mocks = vi.hoisted(() => ({
  view: undefined as SharedWorkflow | undefined,
  error: null as string | null,
  errorStatus: null as number | null,
  reload: vi.fn(),
}));

vi.mock('@erp-platform/api/useErpResource', () => ({
  useErpResource: () => ({
    data: mocks.view,
    error: mocks.error,
    errorStatus: mocks.errorStatus,
    loading: false,
    reload: mocks.reload,
    updatedAt: null,
  }),
}));
vi.mock('@erp/components/ErpPage', () => ({
  ErpPage: ({ title, children }: { readonly title: string; readonly children: ReactNode }) => (
    <section aria-label={title}>{children}</section>
  ),
}));

import SharedWorkflowPage from './SharedWorkflowPage';

function renderPage() {
  render(
    <MemoryRouter initialEntries={['/erp/workflow/shared/tok']}>
      <Routes>
        <Route path="/erp/workflow/shared/:token" element={<SharedWorkflowPage />} />
      </Routes>
    </MemoryRouter>,
  );
}

afterEach(() => {
  cleanup();
  mocks.view = undefined;
  mocks.error = null;
  mocks.errorStatus = null;
  mocks.reload.mockClear();
});

describe('SharedWorkflowPage', () => {
  it('lists the shared steps in order with where each leads', () => {
    mocks.view = {
      name: 'Invoice reminders',
      description: '',
      steps: [
        {
          id: 'a',
          title: 'Every morning',
          kind: 'trigger',
          data: { title: 'Every morning' },
          next: ['Mail'],
        },
        { id: 'b', title: 'Mail', kind: 'action', data: { title: 'Mail' }, next: [] },
      ],
    };
    renderPage();
    const steps = screen.getByRole('list', { name: 'Steps' });
    expect(within(steps).getAllByRole('listitem')).toHaveLength(2);
    expect(steps.textContent).toContain('Then: Mail');
    fireEvent.change(screen.getByLabelText('Search steps'), { target: { value: 'morning' } });
    expect(within(steps).getAllByRole('listitem')).toHaveLength(1);
    fireEvent.click(screen.getByRole('switch', { name: 'Compact view' }));
    fireEvent.click(screen.getByRole('button', { name: 'Mail' }));
    expect(within(steps).getAllByRole('listitem')).toHaveLength(2);
    expect(screen.getByLabelText('Search steps')).toHaveProperty('value', '');
  });

  it('hides a previously cached workflow as soon as the link is revoked', () => {
    mocks.view = { name: 'Private workflow', description: '', steps: [] };
    mocks.error = 'Revoked';
    mocks.errorStatus = 403;
    renderPage();
    expect(screen.queryByText('Private workflow')).toBeNull();
    expect(screen.getByText('This link does not open a workflow')).toBeTruthy();
  });

  it('explains a link that opens nothing', () => {
    mocks.error = 'Gone';
    mocks.errorStatus = 404;
    renderPage();
    expect(screen.getByText('This link does not open a workflow')).toBeTruthy();
  });

  it('retries a read that failed', () => {
    mocks.error = 'Offline';
    renderPage();
    const alert = screen.getByRole('alert');
    fireEvent.click(within(alert).getByRole('button', { name: 'Try again' }));
    expect(mocks.reload).toHaveBeenCalled();
  });
});
