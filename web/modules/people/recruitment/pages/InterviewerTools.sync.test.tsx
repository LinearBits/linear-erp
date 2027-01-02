// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { InterviewSession } from '../lib/data';
import { InterviewerTools } from './InterviewerTools';

const { toastPush, updateInterviewSession } = vi.hoisted(() => ({
  toastPush: vi.fn(),
  updateInterviewSession: vi.fn(),
}));

vi.mock('@linearbits/sdk/ui', async (original) => ({
  ...(await original<typeof import('@linearbits/sdk/ui')>()),
  useToast: () => ({ push: toastPush }),
}));

vi.mock('@erp-platform/api/useErpResource', () => ({
  invalidateErpResources: vi.fn(),
}));

vi.mock('../lib/data', async (original) => ({
  ...(await original<typeof import('../lib/data')>()),
  updateInterviewSession: (...args: unknown[]) => updateInterviewSession(...args),
}));

const baseSession = (overrides: Partial<InterviewSession> = {}): InterviewSession => ({
  id: 'sess-1',
  title: 'System design',
  status: 'active',
  jobApplicationId: null,
  guestToken: 'tok-1',
  guestLinkEnabled: true,
  guestTokenExpiresAt: '2026-12-01T00:00:00Z',
  canvasLocked: false,
  canvas: { version: 1, prompt: '', language: 'python', code: '', elements: [] },
  notes: 'Initial note',
  questionList: [{ id: 'q1', prompt: 'Explain CAP', asked: false }],
  rubric: [],
  recommendation: '',
  createdAt: '2026-10-01T00:00:00Z',
  updatedAt: '2026-10-01T00:00:00Z',
  endedAt: null,
  ...overrides,
});

beforeEach(() => {
  toastPush.mockReset();
  updateInterviewSession.mockReset().mockResolvedValue(baseSession());
});

afterEach(() => {
  cleanup();
});

describe('InterviewerTools background sync', () => {
  it('syncs updated session notes when clean and keeps dirty local edits intact', () => {
    const first = baseSession({ notes: 'Server v1' });
    const view = render(<InterviewerTools session={first} canEdit />);
    const area = screen.getByLabelText(
      'Interviewer notes (never shown to candidate)',
    ) as HTMLTextAreaElement;
    expect(area.value).toBe('Server v1');

    // Clean notes accept a background refresh.
    view.rerender(<InterviewerTools session={baseSession({ notes: 'Server v2' })} canEdit />);
    expect(area.value).toBe('Server v2');

    // Once dirty, background updates do not overwrite what the interviewer is typing.
    fireEvent.change(area, { target: { value: 'Unsaved local draft' } });
    view.rerender(<InterviewerTools session={baseSession({ notes: 'Server v3' })} canEdit />);
    expect(area.value).toBe('Unsaved local draft');
  });

  it('syncs updated questionList when idle and uses distinct UUIDs for added questions', () => {
    const view = render(<InterviewerTools session={baseSession()} canEdit />);
    fireEvent.click(screen.getByRole('tab', { name: 'Questions (1)' }));
    expect(screen.getByText('Explain CAP')).toBeTruthy();

    view.rerender(
      <InterviewerTools
        session={baseSession({
          questionList: [
            { id: 'q1', prompt: 'Explain CAP', asked: false },
            { id: 'q2', prompt: 'Compare MVCC', asked: true },
          ],
        })}
        canEdit
      />,
    );
    expect(screen.getByText('Compare MVCC')).toBeTruthy();

    const input = screen.getByLabelText('New interview question');
    fireEvent.change(input, { target: { value: 'Ask about sharding' } });
    fireEvent.submit(input.closest('form')!);
    fireEvent.change(input, { target: { value: 'Ask about indexes' } });
    fireEvent.submit(input.closest('form')!);

    const lastPayload = updateInterviewSession.mock.calls.at(-1)?.[1] as {
      questions: readonly { id: string; prompt: string }[];
    };
    const ids = lastPayload.questions.map((q) => q.id);
    expect(new Set(ids).size).toBe(ids.length);
  });
});
