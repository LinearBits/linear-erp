// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import type { InterviewSession } from '../lib/data';
import { InterviewerTools } from './InterviewerTools';

const data = vi.hoisted(() => ({ updateInterviewSession: vi.fn(() => Promise.resolve()) }));
vi.mock('../lib/data', () => data);
vi.mock('../components/Scorecard', () => ({ Scorecard: () => null }));

afterEach(() => {
  cleanup();
  vi.clearAllMocks();
});

const session: InterviewSession = {
  id: 's1',
  title: 'Interview — Ada',
  status: 'active',
  jobApplicationId: '',
  guestToken: '',
  guestLinkEnabled: false,
  guestLinkExpiresAt: '',
  canvasLocked: false,
  canvas: {},
  recommendation: '',
  notes: '',
  questions: 0,
  questionList: [],
  rubric: [],
  createdAt: '',
  updatedAt: '',
  endedAt: '',
};

const selected = () =>
  screen.getAllByRole('tab').find((tab) => tab.getAttribute('aria-selected') === 'true')
    ?.textContent;

describe('InterviewerTools tabs', () => {
  it('moves to the next tab with the arrow that points forward', () => {
    render(<InterviewerTools session={session} canEdit />);
    fireEvent.keyDown(screen.getByRole('tab', { name: 'Private notes' }), { key: 'ArrowRight' });
    expect(selected()).toBe('Questions (0)');
  });

  it('reads the arrows the other way round right to left', () => {
    render(
      <div dir="rtl" style={{ direction: 'rtl' }}>
        <InterviewerTools session={session} canEdit />
      </div>,
    );
    fireEvent.keyDown(screen.getByRole('tab', { name: 'Private notes' }), { key: 'ArrowLeft' });
    expect(selected()).toBe('Questions (0)');
    fireEvent.keyDown(screen.getByRole('tab', { name: 'Questions (0)' }), { key: 'ArrowRight' });
    expect(selected()).toBe('Private notes');
  });
});

describe('InterviewerTools panels', () => {
  it('names each panel by its tab and jumps to the last tab with End', () => {
    render(<InterviewerTools session={session} canEdit />);
    expect(screen.getByRole('tabpanel', { name: 'Private notes' })).toBeTruthy();
    fireEvent.keyDown(screen.getByRole('tab', { name: 'Private notes' }), { key: 'End' });
    expect(selected()).toBe('Scorecard');
    expect(document.activeElement).toBe(screen.getByRole('tab', { name: 'Scorecard' }));
    expect(screen.getByRole('tabpanel', { name: 'Scorecard' })).toBeTruthy();
  });
});

describe('InterviewerTools edits', () => {
  it('reports unsaved notes until they save', async () => {
    const onDirtyChange = vi.fn();
    render(<InterviewerTools session={session} canEdit onDirtyChange={onDirtyChange} />);
    fireEvent.change(
      screen.getByRole('textbox', { name: 'Interviewer notes (never shown to candidate)' }),
      { target: { value: 'Clear thinker' } },
    );
    expect(onDirtyChange).toHaveBeenLastCalledWith(true);
    expect(screen.getByText('Unsaved changes')).toBeTruthy();

    fireEvent.click(screen.getByRole('button', { name: 'Save notes' }));
    await waitFor(() => expect(onDirtyChange).toHaveBeenLastCalledWith(false));
    expect(data.updateInterviewSession).toHaveBeenCalledWith('s1', { notes: 'Clear thinker' });
    expect(screen.queryByText('Unsaved changes')).toBeNull();
  });

  it('puts focus on the question field after a question is removed', () => {
    render(
      <InterviewerTools
        session={{
          ...session,
          questions: 1,
          questionList: [{ id: 'q1', prompt: 'Explain a hash map', asked: false }],
        }}
        canEdit
      />,
    );
    fireEvent.click(screen.getByRole('tab', { name: 'Questions (1)' }));
    fireEvent.click(screen.getByRole('button', { name: 'Remove question "Explain a hash map"' }));
    expect(document.activeElement).toBe(
      screen.getByRole('textbox', { name: 'New interview question' }),
    );
    expect(screen.getByText('No questions queued')).toBeTruthy();
  });
});

describe('InterviewerTools question saves', () => {
  const queued = {
    ...session,
    questions: 2,
    questionList: [
      { id: 'q1', prompt: 'Explain a hash map', asked: false },
      { id: 'q2', prompt: 'Design a queue', asked: false },
    ],
  };

  it('puts the saved list back when a change is refused', async () => {
    data.updateInterviewSession.mockRejectedValueOnce(new Error('offline'));
    render(<InterviewerTools session={queued} canEdit />);
    fireEvent.click(screen.getByRole('tab', { name: 'Questions (2)' }));
    fireEvent.click(screen.getByRole('button', { name: 'Remove question "Design a queue"' }));
    expect(screen.queryByText('Design a queue')).toBeNull();
    expect(await screen.findByText('Design a queue')).toBeTruthy();
    expect(screen.getByRole('tab', { name: 'Questions (2)' })).toBeTruthy();
  });

  it('sends quick changes one at a time, the newest list last', async () => {
    let finishFirst: () => void = () => undefined;
    data.updateInterviewSession.mockImplementationOnce(
      () => new Promise<void>((resolve) => (finishFirst = resolve)),
    );
    render(<InterviewerTools session={queued} canEdit />);
    fireEvent.click(screen.getByRole('tab', { name: 'Questions (2)' }));
    fireEvent.click(screen.getByRole('checkbox', { name: 'Mark "Explain a hash map" as asked' }));
    fireEvent.click(screen.getByRole('checkbox', { name: 'Mark "Design a queue" as asked' }));
    fireEvent.click(screen.getByRole('button', { name: 'Remove question "Explain a hash map"' }));
    expect(data.updateInterviewSession).toHaveBeenCalledTimes(1);

    finishFirst();
    await waitFor(() => expect(data.updateInterviewSession).toHaveBeenCalledTimes(2));
    expect(data.updateInterviewSession).toHaveBeenLastCalledWith('s1', {
      questions: [{ id: 'q2', prompt: 'Design a queue', asked: true }],
    });
  });
});
