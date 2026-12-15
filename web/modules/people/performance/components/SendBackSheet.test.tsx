// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { callErpFunction } from '@erp-platform/api/client';
import type { Review } from '../lib/performanceHub';
import { SendBackSheet } from './SendBackSheet';

vi.mock('@erp-platform/api/client', () => ({ callErpFunction: vi.fn() }));

afterEach(() => {
  cleanup();
  vi.mocked(callErpFunction).mockReset();
});

const review: Review = {
  id: 'r1',
  employeeId: 'e1',
  reviewerId: 'e2',
  name: 'Annual review',
  start: '2026-01-01',
  end: '2026-12-31',
  score: 4,
  stage: 'submitted',
  updatedAt: '',
};

describe('SendBackSheet', () => {
  it('names the reason field without the required mark and marks it required', () => {
    render(
      <MemoryRouter>
        <SendBackSheet
          review={review}
          subtitle="Ana"
          onClose={() => undefined}
          onSent={() => undefined}
        />
      </MemoryRouter>,
    );
    const reason = screen.getByRole('textbox', { name: 'What should change' });
    expect(reason.getAttribute('aria-required')).toBe('true');
    expect(screen.getByRole('button', { name: 'Send back' })).toHaveProperty('disabled', true);
  });

  it('asks before discarding a typed reason, and closes at once when blank', () => {
    const onClose = vi.fn();
    render(
      <MemoryRouter>
        <SendBackSheet review={review} subtitle="Ana" onClose={onClose} onSent={() => undefined} />
      </MemoryRouter>,
    );
    fireEvent.change(screen.getByRole('textbox', { name: 'What should change' }), {
      target: { value: 'Add examples' },
    });
    fireEvent.click(screen.getByRole('button', { name: 'Cancel' }));
    expect(onClose).not.toHaveBeenCalled();
    fireEvent.click(screen.getByRole('button', { name: 'Keep writing' }));
    expect(onClose).not.toHaveBeenCalled();
    fireEvent.click(screen.getByRole('button', { name: 'Cancel' }));
    fireEvent.click(screen.getByRole('button', { name: 'Discard changes' }));
    expect(onClose).toHaveBeenCalledTimes(1);

    fireEvent.change(screen.getByRole('textbox', { name: 'What should change' }), {
      target: { value: '   ' },
    });
    fireEvent.click(screen.getByRole('button', { name: 'Cancel' }));
    expect(onClose).toHaveBeenCalledTimes(2);
  });

  it('sends the trimmed reason once and hands the review back', async () => {
    vi.mocked(callErpFunction).mockResolvedValue({});
    const onSent = vi.fn();
    render(
      <MemoryRouter>
        <SendBackSheet review={review} subtitle="Ana" onClose={() => undefined} onSent={onSent} />
      </MemoryRouter>,
    );
    fireEvent.change(screen.getByRole('textbox', { name: 'What should change' }), {
      target: { value: ' Add examples ' },
    });
    const send = screen.getByRole('button', { name: 'Send back' });
    fireEvent.click(send);
    fireEvent.click(send);
    await waitFor(() => expect(onSent).toHaveBeenCalledWith(review));
    expect(callErpFunction).toHaveBeenCalledTimes(1);
    expect(callErpFunction).toHaveBeenCalledWith('rejectPerformanceReview', {
      id: 'r1',
      reason: 'Add examples',
    });
  });
});
