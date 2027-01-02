// @vitest-environment happy-dom
import { act, cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { InterviewSession } from '../lib/data';
import { Scorecard } from './Scorecard';

const { toastPush, updateInterviewScorecard } = vi.hoisted(() => ({
  toastPush: vi.fn(),
  updateInterviewScorecard: vi.fn(),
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
  updateInterviewScorecard: (...args: unknown[]) => updateInterviewScorecard(...args),
}));

const session: InterviewSession = {
  id: 'sess-1',
  title: 'Architecture review',
  status: 'active',
  jobApplicationId: null,
  guestToken: 'tok-1',
  guestLinkEnabled: true,
  guestTokenExpiresAt: '2026-12-01T00:00:00Z',
  canvasLocked: false,
  canvas: { version: 1, prompt: '', language: 'python', code: '', elements: [] },
  notes: '',
  questionList: [],
  rubric: [{ id: 'r1', label: 'Problem solving', score: null, comment: '' }],
  recommendation: '',
  createdAt: '2026-10-01T00:00:00Z',
  updatedAt: '2026-10-01T00:00:00Z',
  endedAt: null,
};

beforeEach(() => {
  toastPush.mockReset();
  updateInterviewScorecard.mockReset();
});

afterEach(() => {
  cleanup();
});

describe('Scorecard busy state', () => {
  it('disables adding criteria and editing recommendation while a save is in flight', async () => {
    let resolveSave!: () => void;
    updateInterviewScorecard.mockImplementation(
      () =>
        new Promise<InterviewSession>((resolve) => {
          resolveSave = () => resolve(session);
        }),
    );

    render(<Scorecard session={session} editable />);

    // Type a criterion label first, dirty the card, then trigger save.
    const criterionInput = screen.getByLabelText('New criterion') as HTMLInputElement;
    fireEvent.change(criterionInput, { target: { value: 'Ownership' } });
    fireEvent.click(screen.getByRole('button', { name: 'Problem solving: 4 of 5' }));
    fireEvent.click(screen.getByRole('button', { name: 'Save scorecard' }));

    const addButton = screen.getByRole('button', { name: 'Add' }) as HTMLButtonElement;
    const hireButton = screen.getByRole('button', { name: 'Strong hire' }) as HTMLButtonElement;
    expect(criterionInput.disabled).toBe(true);
    expect(addButton.disabled).toBe(true);
    expect(hireButton.disabled).toBe(true);

    // Submitting the form directly while busy must not append 'Ownership'.
    fireEvent.submit(criterionInput.closest('form')!);
    expect(screen.queryByText('Ownership')).toBeNull();

    await act(async () => {
      resolveSave();
    });
  });
});
