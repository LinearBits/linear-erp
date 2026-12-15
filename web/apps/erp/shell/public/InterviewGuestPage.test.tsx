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
  fetchPublicInterviewSession: async (token: string) =>
    token === 'one'
      ? {
          title: 'Design session',
          candidate_name: 'Dana',
          initial_code: 'line 1\nline 2',
          language: 'TypeScript',
        }
      : { title: 'Second session' },
}));

function openRoom() {
  render(
    <MemoryRouter initialEntries={['/interview/one']}>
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
