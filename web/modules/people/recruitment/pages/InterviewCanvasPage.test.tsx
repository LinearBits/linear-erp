// @vitest-environment happy-dom
import type { ReactNode } from 'react';
import { cleanup, fireEvent, render, screen, within } from '@testing-library/react';
import { MemoryRouter, Route, Routes, useLocation } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { DEFAULT_ERP_PREFS, updateErpPrefs } from '@erp/hooks/useErpPrefs';
import type { InterviewSession } from '../lib/data';

const ROOM = 'recruitment:interviews:canvas:s1';

const state = vi.hoisted(() => ({
  failing: new Set<string>(),
  reloads: new Map<string, ReturnType<typeof vi.fn>>(),
  fixtures: new Map<string, unknown>(),
}));

vi.mock('@erp-platform/api/client', () => ({ erpRequest: vi.fn(), listEntities: vi.fn() }));
vi.mock('@erp-platform/api/useErpResource', () => ({
  invalidateErpResources: vi.fn(),
  useErpResource: (key: string | null) => {
    const failed = key !== null && state.failing.has(key);
    let reload = state.reloads.get(key ?? '');
    if (!reload) {
      reload = vi.fn();
      state.reloads.set(key ?? '', reload);
    }
    return {
      data: key && !failed ? state.fixtures.get(key) : undefined,
      error: failed ? 'Offline' : null,
      errorStatus: null,
      loading: false,
      updatedAt: failed ? null : Date.now(),
      reload,
    };
  },
}));
vi.mock('@erp/hooks/useErpSession', () => ({ useErpCan: () => () => true }));
vi.mock('@erp/hooks/useErpWorkspaces', () => ({
  useErpCurrentWorkspace: () => ({ email: 'interviewer@example.com' }),
}));
vi.mock('./useRoomSocket', () => ({
  useRoomSocket: () => ({ state: 'offline', peers: [], broadcast: vi.fn() }),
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

import InterviewCanvasPage from './InterviewCanvasPage';

const session: InterviewSession = {
  id: 's1',
  title: 'Interview — Ada',
  status: 'active',
  jobApplicationId: '',
  guestToken: 'tok',
  guestLinkEnabled: true,
  guestLinkExpiresAt: '',
  canvasLocked: false,
  canvas: { language: 'python', prompt: 'Reverse a list', code: '' },
  recommendation: '',
  notes: '',
  questions: 0,
  questionList: [],
  rubric: [],
  createdAt: '',
  updatedAt: '',
  endedAt: '',
};

function Path() {
  return <output data-testid="path">{useLocation().pathname}</output>;
}

function renderRoom() {
  render(
    <MemoryRouter initialEntries={['/erp/recruitment/interviews/s1/canvas']}>
      <Routes>
        <Route
          path="/erp/recruitment/interviews/:sessionId/canvas"
          element={<InterviewCanvasPage />}
        />
        <Route path="*" element={null} />
      </Routes>
      <Path />
    </MemoryRouter>,
  );
}

afterEach(() => {
  cleanup();
  state.failing.clear();
  state.reloads.clear();
  state.fixtures.clear();
  updateErpPrefs(() => DEFAULT_ERP_PREFS);
});

describe('InterviewCanvasPage', () => {
  it('opens the shared canvas beside the private interviewer tools', () => {
    state.fixtures.set(ROOM, session);
    renderRoom();
    const room = screen.getByRole('region', { name: 'Interview — Ada' });
    expect(
      (
        within(room).getByRole('textbox', {
          name: 'Problem prompt (visible to candidate)',
        }) as HTMLTextAreaElement
      ).value,
    ).toBe('Reverse a list');
    expect(screen.getByRole('tab', { name: 'Private notes' })).toBeTruthy();
    expect(screen.getByText('Snapshot mode')).toBeTruthy();
  });

  it('asks before leaving the room with unsaved private notes', () => {
    state.fixtures.set(ROOM, session);
    renderRoom();
    fireEvent.change(
      screen.getByRole('textbox', { name: 'Interviewer notes (never shown to candidate)' }),
      { target: { value: 'Strong on trade-offs' } },
    );
    expect(screen.getByText('Unsaved changes')).toBeTruthy();

    fireEvent.click(screen.getByRole('link', { name: 'All interviews' }));
    const ask = screen.getByRole('alertdialog', { name: 'Discard changes?' });
    expect(screen.getByTestId('path').textContent).toBe('/erp/recruitment/interviews/s1/canvas');

    fireEvent.click(within(ask).getByRole('button', { name: 'Discard changes' }));
    expect(screen.getByTestId('path').textContent).toBe('/erp/recruitment/interviews');
  });

  it('leaves at once when nothing is unsaved', () => {
    state.fixtures.set(ROOM, session);
    renderRoom();
    fireEvent.click(screen.getByRole('link', { name: 'All interviews' }));
    expect(screen.queryByRole('alertdialog')).toBeNull();
    expect(screen.getByTestId('path').textContent).toBe('/erp/recruitment/interviews');
  });

  it('retries a room that could not load', () => {
    state.failing.add(ROOM);
    renderRoom();
    const alert = screen.getByRole('alert');
    expect(alert.textContent).toContain('Interview room could not load');
    fireEvent.click(within(alert).getByRole('button', { name: 'Try again' }));
    expect(state.reloads.get(ROOM)).toHaveBeenCalledTimes(1);
  });
});
