// @vitest-environment happy-dom
import { type ReactNode } from 'react';
import { act, cleanup, fireEvent, render, screen } from '@testing-library/react';
import { Link, MemoryRouter, Route, Routes } from 'react-router-dom';
import { afterEach, expect, it, vi } from 'vitest';
import { InterviewGuestPage } from './InterviewGuestPage';

vi.mock('./PublicSiteFrame', () => ({
  PublicSiteFrame: ({ children }: { children: ReactNode }) => children,
}));
vi.mock('@erp/platform/publicApi', () => ({
  interviewCanvasWsUrl: (token: string) => 'wss://example.invalid/' + token,
  fetchPublicInterviewSession: async (token: string) => {
    if (token === 'one') {
      return {
        title: 'Design session',
        candidate_name: 'Dana',
        initial_code: 'line 1\nline 2',
        language: 'TypeScript',
      };
    }
    if (token === 'canvas') {
      return {
        id: 'sess-canvas',
        title: 'Algorithms round',
        status: 'active',
        canvas_locked: false,
        canvas: {
          code: 'function solve() {\n  return 42;\n}',
          language: 'typescript',
          prompt: 'Return forty-two in O(1) time.',
        },
      };
    }
    if (token === 'locked') {
      return {
        id: 'sess-locked',
        title: 'Locked round',
        status: 'active',
        canvas_locked: true,
        canvas: {
          code: 'const frozen = true;',
          language: 'javascript',
          prompt: 'Read-only prompt',
        },
      };
    }
    return { title: 'Second session' };
  },
}));

function openRoom(initialEntry = '/interview/one') {
  render(
    <MemoryRouter initialEntries={[initialEntry]}>
      <Link to="/interview/two">Other interview</Link>
      <Routes>
        <Route path="/interview/:token" element={<InterviewGuestPage />} />
      </Routes>
    </MemoryRouter>,
  );
}

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

it('keeps the prompt and editor usable when a live connection is unavailable', async () => {
  vi.stubGlobal('WebSocket', undefined);
  openRoom();
  fireEvent.click(await screen.findByRole('button', { name: 'Join interview room' }));
  const editor = screen.getByRole<HTMLTextAreaElement>('textbox', {
    name: 'Shared workspace editor',
  });
  expect(editor.value).toBe('line 1\nline 2');
  expect(screen.getByText('2 lines')).toBeTruthy();
  expect(screen.getByText(/Copy your edits/)).toBeTruthy();
  fireEvent.click(screen.getByRole('button', { name: 'Wrap lines' }));
  expect(editor.getAttribute('wrap')).toBe('off');
  fireEvent.change(editor, { target: { value: 'local copy' } });
  expect(screen.getByText('1 line')).toBeTruthy();
  expect(screen.getByRole('button', { name: 'Copy code' })).toBeTruthy();
});

it('closes the previous room and requires a fresh name and join when the invitation changes', async () => {
  const close = vi.fn();
  const send = vi.fn();
  const sockets: { onopen?: () => void }[] = [];
  class TestSocket {
    close = close;
    send = send;
    onopen?: () => void;
    constructor() {
      sockets.push(this);
    }
  }
  vi.stubGlobal('WebSocket', TestSocket);
  openRoom();
  fireEvent.click(await screen.findByRole('button', { name: 'Join interview room' }));
  act(() => sockets[0]?.onopen?.());
  expect(send).toHaveBeenCalledWith(JSON.stringify({ type: 'join', name: 'Dana' }));
  fireEvent.click(screen.getByRole('link', { name: 'Other interview' }));
  await screen.findByText('Second session');
  expect(close).toHaveBeenCalledOnce();
  expect(sockets).toHaveLength(1);
  const name = screen.getByRole<HTMLInputElement>('textbox', { name: 'Your display name' });
  expect(name.value).toBe('');
  fireEvent.change(name, { target: { value: '  ' } });
  expect(
    screen.getByRole<HTMLButtonElement>('button', { name: 'Join interview room' }).disabled,
  ).toBe(true);
  expect(screen.queryByRole('textbox', { name: 'Shared workspace editor' })).toBeNull();
});

it('hydrates from nested canvas payload, emits code ops, and applies interviewer code/prompt/lock/ended frames', async () => {
  const send = vi.fn();
  const close = vi.fn();
  const sockets: {
    readyState: number;
    onopen?: () => void;
    onmessage?: (evt: { data: string }) => void;
  }[] = [];
  class TestSocket {
    static OPEN = 1;
    readyState = 1;
    close = close;
    send = send;
    onopen?: () => void;
    onmessage?: (evt: { data: string }) => void;
    constructor() {
      sockets.push(this);
    }
  }
  vi.stubGlobal('WebSocket', TestSocket);
  openRoom('/interview/canvas');

  expect(await screen.findByText('typescript')).toBeTruthy();
  const nameInput = screen.getByRole<HTMLInputElement>('textbox', { name: 'Your display name' });
  fireEvent.change(nameInput, { target: { value: 'Alex' } });
  fireEvent.click(screen.getByRole('button', { name: 'Join interview room' }));

  const editor = screen.getByRole<HTMLTextAreaElement>('textbox', {
    name: 'Shared workspace editor',
  });
  expect(editor.value).toBe('function solve() {\n  return 42;\n}');
  expect(editor.readOnly).toBe(false);
  expect(screen.getByText('Return forty-two in O(1) time.')).toBeTruthy();
  expect(screen.getByText(/Language: typescript/)).toBeTruthy();

  act(() => sockets[0]?.onopen?.());
  expect(send).toHaveBeenCalledWith(JSON.stringify({ type: 'join', name: 'Alex' }));

  fireEvent.change(editor, { target: { value: 'function solve() {\n  return 99;\n}' } });
  expect(send).toHaveBeenLastCalledWith(
    JSON.stringify({
      type: 'op',
      op: { kind: 'code', code: 'function solve() {\n  return 99;\n}' },
    }),
  );

  // Inbound interviewer code + language op
  act(() => {
    sockets[0]?.onmessage?.({
      data: JSON.stringify({
        type: 'op',
        from: 'interviewer-1',
        op: { kind: 'code', code: 'def solve():\n    return 7', language: 'python' },
      }),
    });
  });
  expect(editor.value).toBe('def solve():\n    return 7');
  expect(screen.getByText(/Language: python/)).toBeTruthy();

  // Inbound interviewer prompt op
  act(() => {
    sockets[0]?.onmessage?.({
      data: JSON.stringify({
        type: 'op',
        from: 'interviewer-1',
        op: { kind: 'prompt', prompt: 'Updated problem statement' },
      }),
    });
  });
  expect(screen.getByText('Updated problem statement')).toBeTruthy();

  // Inbound lock op blocks guest edits
  send.mockClear();
  act(() => {
    sockets[0]?.onmessage?.({
      data: JSON.stringify({
        type: 'op',
        from: 'interviewer-1',
        op: { kind: 'lock', locked: true },
      }),
    });
  });
  expect(editor.readOnly).toBe(true);
  expect(screen.getByText('Read-only')).toBeTruthy();
  fireEvent.change(editor, { target: { value: 'attempt while locked' } });
  expect(editor.value).toBe('def solve():\n    return 7');
  expect(send).not.toHaveBeenCalled();

  // Unlock restores guest editing, then session_ended permanently locks
  act(() => {
    sockets[0]?.onmessage?.({
      data: JSON.stringify({
        type: 'room_state',
        locked: false,
      }),
    });
  });
  expect(editor.readOnly).toBe(false);

  act(() => {
    sockets[0]?.onmessage?.({
      data: JSON.stringify({ type: 'session_ended' }),
    });
  });
  expect(editor.readOnly).toBe(true);
  expect(screen.getByText('Session ended')).toBeTruthy();
  fireEvent.change(editor, { target: { value: 'attempt after ended' } });
  expect(editor.value).toBe('def solve():\n    return 7');
  expect(send).not.toHaveBeenCalled();
});

it('enforces read-only editor initially when canvas_locked is true', async () => {
  vi.stubGlobal('WebSocket', undefined);
  openRoom('/interview/locked');
  const nameInput = await screen.findByRole<HTMLInputElement>('textbox', {
    name: 'Your display name',
  });
  fireEvent.change(nameInput, { target: { value: 'Sam' } });
  fireEvent.click(screen.getByRole('button', { name: 'Join interview room' }));

  const editor = screen.getByRole<HTMLTextAreaElement>('textbox', {
    name: 'Shared workspace editor',
  });
  expect(editor.value).toBe('const frozen = true;');
  expect(editor.readOnly).toBe(true);
  expect(screen.getByText('Read-only')).toBeTruthy();
  fireEvent.change(editor, { target: { value: 'mutated' } });
  expect(editor.value).toBe('const frozen = true;');
});
