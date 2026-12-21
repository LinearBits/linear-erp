/**
 * @vitest-environment happy-dom
 */
import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { CountdownTimerRadial } from './CountdownTimerRadial';
import { CountdownTimerSpan, formatCountdownDuration } from './CountdownTimerSpan';
import { CountdownWidget } from './CountdownWidget';
import { SortableSection } from './SortableSection';
import { SteppedFlow, SteppedFlowHeader } from './SteppedFlow';
import { SuccessCheck } from './SuccessCheck';

afterEach(cleanup);

describe('studio/workflow components', () => {
  it('SteppedFlow navigates steps and triggers final action', () => {
    const onStepChange = vi.fn();
    const onFinish = vi.fn();
    const steps = [
      { id: 'details', label: 'Details' },
      { id: 'review', label: 'Review' },
    ];
    const { rerender } = render(
      <SteppedFlow steps={steps} currentStep="details" onStepChange={onStepChange}>
        <SteppedFlowHeader title="Create vendor" description="Enter basics" />
      </SteppedFlow>,
    );
    expect(screen.getByRole('status').textContent).toContain('Step 1 of 2 · Details');
    fireEvent.click(screen.getByRole('button', { name: 'Next' }));
    expect(onStepChange).toHaveBeenCalledWith('review');

    rerender(
      <SteppedFlow
        steps={steps}
        currentStep="review"
        onStepChange={onStepChange}
        finalAction={{ label: 'Publish', onClick: onFinish }}
      >
        <SteppedFlowHeader title="Review" />
      </SteppedFlow>,
    );
    fireEvent.click(screen.getByRole('button', { name: 'Publish' }));
    expect(onFinish).toHaveBeenCalledOnce();
    fireEvent.click(screen.getByRole('button', { name: 'Back' }));
    expect(onStepChange).toHaveBeenLastCalledWith('details');
  });

  it('CountdownTimerRadial clamps progress cleanly', () => {
    render(<CountdownTimerRadial progress={140} ariaLabel="Hold timer" />);
    expect(
      screen.getByRole('progressbar', { name: 'Hold timer' }).getAttribute('aria-valuenow'),
    ).toBe('100');
  });

  it('CountdownTimerSpan formats hours, minutes, and seconds', () => {
    expect(formatCountdownDuration(3661)).toEqual({ hours: '01', minutes: '01', seconds: '01' });
    render(<CountdownTimerSpan seconds={3661} />);
    expect(screen.getByText(/Time remaining:/)).toBeTruthy();
    expect(screen.getByLabelText('01 hours, 01 minutes, 01 seconds')).toBeTruthy();
  });

  it('CountdownWidget displays non-zero segments with separators', () => {
    render(<CountdownWidget days={0} hours={2} minutes={15} seconds={9} />);
    const timer = screen.getByRole('timer');
    expect(timer.textContent).not.toContain('00d');
    expect(timer.textContent).toContain('02h');
    expect(timer.textContent).toContain('15m');
    expect(timer.textContent).toContain('09s');
  });

  it('SuccessCheck renders accessible status icon when labeled', () => {
    render(<SuccessCheck ariaLabel="Completed" />);
    expect(screen.getByRole('img', { name: 'Completed' })).toBeTruthy();
  });

  it('SortableSection invokes keyboard up/down reorder callbacks', () => {
    const onMove = vi.fn();
    render(
      <SortableSection id="sec-2" label="Taxes" index={1} count={3} onMove={onMove}>
        <div>Tax block</div>
      </SortableSection>,
    );
    fireEvent.click(screen.getByRole('button', { name: 'Move Taxes up' }));
    expect(onMove).toHaveBeenCalledWith(1, 0);
    fireEvent.click(screen.getByRole('button', { name: 'Move Taxes down' }));
    expect(onMove).toHaveBeenCalledWith(1, 2);
  });
});
