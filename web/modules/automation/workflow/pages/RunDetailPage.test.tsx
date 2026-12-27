// @vitest-environment happy-dom
import type { ReactNode } from 'react';
import { act, cleanup, fireEvent, render, screen, within } from '@testing-library/react';
import { MemoryRouter, Route, Routes } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';
import type { RunStepRecord, WorkflowRun } from '../lib/runs';

const mocks = vi.hoisted(() => ({
  run: undefined as WorkflowRun | undefined,
  error: null as string | null,
  reload: vi.fn(),
  retryRun: vi.fn(),
  cancelRun: vi.fn(),
}));

vi.mock('@erp-platform/api/useErpResource', () => ({
  invalidateErpResources: vi.fn(),
  useErpResource: (key: string | null) => {
    const own = key?.startsWith('workflow:runs:run:') ?? false;
    return {
      data: own ? mocks.run : [],
      error: own ? mocks.error : null,
      errorStatus: null,
      loading: false,
      reload: mocks.reload,
      updatedAt: own && mocks.run ? Date.now() - 180_000 : null,
    };
  },
}));
vi.mock('../lib/runs', async (importOriginal) => ({
  ...(await importOriginal<typeof import('../lib/runs')>()),
  retryRun: mocks.retryRun,
  cancelRun: mocks.cancelRun,
}));
vi.mock('@erp/hooks/useErpSession', () => ({ useErpCan: () => () => true }));
vi.mock('@erp/components/ErpPage', () => ({
  ErpPage: ({
    title,
    description,
    actions,
    children,
  }: {
    readonly title: string;
    readonly description?: string;
    readonly actions?: ReactNode;
    readonly children: ReactNode;
  }) => (
    <section aria-label={title}>
      <p>{description}</p>
      <div>{actions}</div>
      {children}
    </section>
  ),
}));

import RunDetailPage from './RunDetailPage';

const STEP: RunStepRecord = {
  nodeId: 'n1',
  status: 'failed',
  error: 'The mail server refused the message',
  skipReason: '',
  attempt: 1,
  inputs: { to: 'ana@example.com' },
  outputs: null,
  startedAt: '2026-11-30T09:00:01Z',
  endedAt: '2026-11-30T09:00:02Z',
  durationMs: 1000,
  itemCount: 0,
  warnings: [],
  reusedFrom: '',
};

const RUN: WorkflowRun = {
  id: 'r1',
  workflowId: 'w1',
  workflowName: 'Invoice reminders',
  status: 'error',
  error: 'A step failed',
  mode: 'manual',
  retryOf: '',
  startedAt: '2026-11-30T09:00:00Z',
  endedAt: '2026-11-30T09:00:04Z',
  createdAt: '2026-11-30T09:00:00Z',
  entityType: '',
  entityName: '',
  startedBy: '',
  parameters: null,
  dataHidden: '',
  steps: [STEP],
  definition: [],
};

function renderPage() {
  const page = () => (
    <MemoryRouter initialEntries={['/erp/workflow/executions/r1']}>
      <Routes>
        <Route path="/erp/workflow/executions/:runId" element={<RunDetailPage />} />
      </Routes>
    </MemoryRouter>
  );
  const view = render(page());
  return () => view.rerender(page());
}

afterEach(() => {
  cleanup();
  mocks.run = undefined;
  mocks.error = null;
  mocks.reload.mockClear();
  mocks.retryRun.mockReset();
  mocks.cancelRun.mockReset();
});

describe('RunDetailPage', () => {
  it('shows the run, its times as dates, its steps, and when it was read', () => {
    mocks.run = RUN;
    renderPage();
    const page = screen.getByRole('region', { name: 'Invoice reminders' });
    expect(page.textContent).toContain('The mail server refused the message');
    const facts = screen.getByRole('list', { name: 'Steps of the run' });
    expect(facts.querySelector('time')?.getAttribute('dateTime')).toBe('2026-11-30T09:00:01.000Z');
    expect(page.querySelectorAll('dd time')).toHaveLength(2);
    expect(page.textContent).toMatch(/Updated 3 min/);
    expect(screen.getByRole('button', { name: 'Retry from failed step' })).toBeTruthy();
  });

  it('says the run has not started when its start time is not a date', () => {
    mocks.run = { ...RUN, startedAt: 'soon', createdAt: '' };
    renderPage();
    expect(screen.getByText('Manual run, not started yet.')).toBeTruthy();
  });

  it('asks before cancelling a live run, with a way back that is not another Cancel', () => {
    mocks.run = { ...RUN, status: 'executing', error: '', endedAt: '' };
    renderPage();
    fireEvent.click(screen.getByRole('button', { name: 'Cancel run' }));
    const dialog = screen.getByRole('alertdialog', { name: 'Cancel this run?' });
    expect(within(dialog).queryByRole('button', { name: 'Cancel' })).toBeNull();
    fireEvent.click(within(dialog).getByRole('button', { name: 'Keep running' }));
    expect(screen.queryByRole('alertdialog')).toBeNull();
  });

  it('hands focus to Retry once the cancelled run reloads without its Cancel run button', async () => {
    mocks.run = { ...RUN, status: 'executing', error: '', endedAt: '' };
    mocks.cancelRun.mockResolvedValue(true);
    const rerender = renderPage();
    const cancel = screen.getByRole('button', { name: 'Cancel run' });
    cancel.focus();
    fireEvent.click(cancel);
    const dialog = screen.getByRole('alertdialog', { name: 'Cancel this run?' });
    await act(async () => {
      fireEvent.click(within(dialog).getByRole('button', { name: 'Cancel run' }));
    });
    expect(mocks.cancelRun).toHaveBeenCalledWith('r1');
    expect(screen.queryByRole('alertdialog')).toBeNull();
    mocks.run = { ...RUN, status: 'cancelled', error: '' };
    rerender();
    expect(screen.queryByRole('button', { name: 'Cancel run' })).toBeNull();
    expect(document.activeElement).toBe(screen.getByRole('button', { name: 'Retry' }));
  });

  it('renders matched-rule trace, draft preview badge, and rule link for decision steps', () => {
    const dtStep: RunStepRecord = {
      ...STEP,
      nodeId: 'dt-step',
      status: 'completed',
      error: '',
      outputs: {
        output: { carrier: 'express' },
        trace: {
          tableId: 'dt-custom-1',
          source: 'draft',
          duration: '48µs',
          steps: [
            {
              nodeId: 'dt_node',
              name: 'Shipping tier',
              type: 'decisionTableNode',
              order: 1,
              matchedRules: ['rule_express'],
              output: { carrier: 'express' },
            },
          ],
        },
      },
    };
    mocks.run = {
      ...RUN,
      status: 'completed',
      error: '',
      mode: 'test',
      steps: [dtStep],
      definition: [
        {
          id: 'dt-step',
          name: 'Choose carrier',
          type: 'decision-table',
          inputs: [{ name: 'tableId', type: 'string', value: 'dt-custom-1' }],
        },
      ],
    };
    renderPage();
    expect(screen.getByText('Draft preview')).toBeTruthy();
    expect(screen.getByText(/Matched rule_express/)).toBeTruthy();
    expect(screen.getByText(/Path taken · 1 step · 48µs/)).toBeTruthy();
  });

  it('keeps Retry focused and busy while the retry starts', async () => {
    mocks.run = RUN;
    mocks.retryRun.mockReturnValue(new Promise(() => undefined));
    renderPage();
    const retry = screen.getByRole('button', { name: 'Retry' });
    retry.focus();
    await act(async () => {
      fireEvent.click(retry);
    });
    expect(mocks.retryRun).toHaveBeenCalledWith('r1', 'start');
    const busy = screen.getByRole('button', { name: /Retrying/ });
    expect(busy.hasAttribute('disabled')).toBe(false);
    expect(busy.getAttribute('aria-busy')).toBe('true');
    expect(document.activeElement).toBe(busy);
    expect(
      screen.getByRole('button', { name: 'Retry from failed step' }).hasAttribute('disabled'),
    ).toBe(true);
  });

  it.each([
    ['executing', 2000],
    ['paused', 60_000],
  ])('reads a run that is %s again after %i ms', async (status, wait) => {
    vi.useFakeTimers();
    try {
      mocks.run = { ...RUN, status, error: '', endedAt: '' };
      renderPage();
      await act(() => vi.advanceTimersByTimeAsync(wait - 100));
      expect(mocks.reload).not.toHaveBeenCalled();
      await act(() => vi.advanceTimersByTimeAsync(200));
      expect(mocks.reload).toHaveBeenCalledTimes(1);
    } finally {
      vi.useRealTimers();
    }
  });

  it('offers a retry when the run cannot be read', () => {
    mocks.error = 'Offline';
    renderPage();
    const alert = screen.getByRole('alert');
    expect(alert.textContent).toContain('This run could not be opened');
    fireEvent.click(within(alert).getByRole('button', { name: 'Try again' }));
    expect(mocks.reload).toHaveBeenCalled();
  });
});
