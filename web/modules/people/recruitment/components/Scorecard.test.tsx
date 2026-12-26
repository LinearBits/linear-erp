// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import type { InterviewSession } from '../lib/data';
import { Scorecard } from './Scorecard';

const data = vi.hoisted(() => ({
  updateInterviewScorecard: vi.fn(() => Promise.resolve()),
}));
vi.mock('../lib/data', () => data);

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
  rubric: [{ id: 'a', label: 'Depth', score: 0, comment: '' }],
  createdAt: '',
  updatedAt: '',
  endedAt: '',
};

describe('Scorecard', () => {
  it('clears the unsaved marker once the card saves, before the room reloads', async () => {
    render(<Scorecard session={session} editable />);

    fireEvent.click(screen.getByRole('button', { name: 'Depth: 4 of 5' }));
    expect(screen.getByText('Unsaved changes')).toBeTruthy();

    fireEvent.click(screen.getByRole('button', { name: 'Save scorecard' }));

    await waitFor(() =>
      expect(data.updateInterviewScorecard).toHaveBeenCalledWith(
        's1',
        [{ id: 'a', label: 'Depth', score: 4, comment: '' }],
        '',
      ),
    );
    await waitFor(() => expect(screen.queryByText('Unsaved changes')).toBeNull());
    expect(
      (screen.getByRole('button', { name: 'Save scorecard' }) as HTMLButtonElement).disabled,
    ).toBe(true);
  });

  it('reports unsaved edits and moves focus to the new-criterion field after a removal', () => {
    const onDirtyChange = vi.fn();
    render(<Scorecard session={session} editable onDirtyChange={onDirtyChange} />);
    expect(onDirtyChange).toHaveBeenLastCalledWith(false);

    fireEvent.click(screen.getByRole('button', { name: 'Remove Depth' }));
    expect(onDirtyChange).toHaveBeenLastCalledWith(true);
    expect(document.activeElement).toBe(screen.getByRole('textbox', { name: 'New criterion' }));
  });
});
