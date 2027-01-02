// @vitest-environment happy-dom
import type { ReactNode } from 'react';
import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { MemoryRouter, Route, Routes, useLocation } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { DEFAULT_ERP_PREFS, updateErpPrefs } from '@erp/hooks/useErpPrefs';
import type { InterviewSession } from '../lib/data';

const ROOM = 'recruitment:interviews:canvas:s1';

const state = vi.hoisted(() => ({
  failing: new Set<string>(),
  reloads: new Map<string, ReturnType<typeof vi.fn>>(),
  fixtures: new Map<string, unknown>(),
  broadcast: vi.fn(),
  request: vi.fn(),
}));

vi.mock('@erp-platform/api/client', () => ({ erpRequest: state.request, listEntities: vi.fn() }));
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
  useRoomSocket: () => ({ state: 'offline', peers: [], broadcast: state.broadcast }),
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
  const tree = () => (
    <MemoryRouter initialEntries={['/erp/recruitment/interviews/s1/canvas']}>
      <Routes>
        <Route
          path="/erp/recruitment/interviews/:sessionId/canvas"
          element={<InterviewCanvasPage />}
        />
        <Route path="*" element={null} />
      </Routes>
      <Path />
    </MemoryRouter>
  );
  const view = render(tree());
  return () => view.rerender(tree());
}

afterEach(() => {
  cleanup();
  state.failing.clear();
  state.reloads.clear();
  state.fixtures.clear();
  state.broadcast.mockReset();
  state.request.mockReset();
  updateErpPrefs(() => DEFAULT_ERP_PREFS);
});

describe('InterviewCanvasPage', () => {
  it('expands the code editor and saves the shared snapshot with a keyboard shortcut', async () => {
    state.fixtures.set(ROOM, session);
    const canvas = { ...session.canvas, code: 'print(42)' };
    state.request.mockResolvedValue({ data: { ...session, canvas } });
    renderRoom();
    const code = screen.getByRole('textbox', { name: 'Shared scratchpad / solution code' });
    fireEvent.click(screen.getByRole('button', { name: 'Expand editor' }));
    expect(code.getAttribute('rows')).toBe('32');
    fireEvent.change(code, { target: { value: 'print(42)' } });
    expect(screen.getByText(/Canvas changes since/)).toBeTruthy();
    fireEvent.keyDown(code, { key: 's', ctrlKey: true });
    await waitFor(() => expect(screen.getByText(/Canvas matches the saved snapshot/)).toBeTruthy());
    expect(state.request).toHaveBeenCalledWith(expect.any(String), {
      method: 'PATCH',
      body: { canvas },
    });
  });

  it('asks before leaving unsaved canvas edits and restores a saved snapshot explicitly', () => {
    state.fixtures.set(ROOM, session);
    renderRoom();
    const code = screen.getByRole('textbox', { name: 'Shared scratchpad / solution code' });
    fireEvent.change(code, { target: { value: 'Draft' } });
    fireEvent.click(screen.getByRole('link', { name: 'All interviews' }));
    expect(screen.getByRole('alertdialog', { name: 'Discard changes?' })).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Keep editing' }));
    fireEvent.click(screen.getByRole('button', { name: 'Restore snapshot' }));
    const restore = screen.getByRole('alertdialog', { name: 'Restore the saved canvas?' });
    fireEvent.click(within(restore).getByRole('button', { name: 'Restore' }));
    expect(code).toHaveProperty('value', '');
    expect(state.broadcast).toHaveBeenLastCalledWith({
      kind: 'code',
      code: '',
      language: 'python',
    });
  });

  it('preserves the draft and blocks saving if the stored snapshot changes', () => {
    state.fixtures.set(ROOM, session);
    const refresh = renderRoom();
    const code = screen.getByRole('textbox', { name: 'Shared scratchpad / solution code' });
    fireEvent.change(code, { target: { value: 'My version' } });
    state.fixtures.set(ROOM, { ...session, canvas: { ...session.canvas, code: 'New version' } });
    refresh();
    expect(code).toHaveProperty('value', 'My version');
    expect(screen.getByText(/The saved snapshot changed/)).toBeTruthy();
    expect(screen.getByRole('button', { name: 'Save snapshot' }).hasAttribute('disabled')).toBe(
      true,
    );
    fireEvent.keyDown(code, { key: 's', metaKey: true });
    expect(state.request).not.toHaveBeenCalled();
  });

  it('closes the restore confirmation dialog when the interview becomes read-only', () => {
    state.fixtures.set(ROOM, session);
    const refresh = renderRoom();
    fireEvent.change(screen.getByRole('textbox', { name: 'Shared scratchpad / solution code' }), {
      target: { value: 'Draft' },
    });
    fireEvent.click(screen.getByRole('button', { name: 'Restore snapshot' }));
    expect(screen.getByRole('alertdialog', { name: 'Restore the saved canvas?' })).toBeTruthy();

    state.fixtures.set(ROOM, { ...session, status: 'ended' });
    refresh();
    expect(screen.queryByRole('alertdialog', { name: 'Restore the saved canvas?' })).toBeNull();
  });

  it('keeps ended rooms read-only until the interview reopens', () => {
    state.fixtures.set(ROOM, { ...session, status: 'ended' });
    renderRoom();
    const code = screen.getByRole('textbox', { name: 'Shared scratchpad / solution code' });
    expect(code).toHaveProperty('readOnly', true);
    expect(screen.queryByRole('button', { name: 'Save snapshot' })).toBeNull();
    expect(screen.getByRole('button', { name: 'Reopen interview' })).toBeTruthy();
  });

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
