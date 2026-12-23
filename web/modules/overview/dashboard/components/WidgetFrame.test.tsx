/**
 * @vitest-environment happy-dom
 */
import { useState } from 'react';
import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { SPAN_CLASS, WidgetBoundary } from './WidgetFrame';

vi.mock('@/lib/telemetry/crashReporter', () => ({ reportCrash: vi.fn() }));

afterEach(cleanup);

function LongerPeriodOffer() {
  const [crashed, setCrashed] = useState(false);
  if (crashed) throw new Error('Unreadable period');
  return (
    <button tabIndex={0} type="button" onClick={() => setCrashed(true)}>
      Show 90 days
    </button>
  );
}

describe('WidgetBoundary', () => {
  it('keeps the failure at the widget’s width and hands focus to Try again', () => {
    const quiet = vi.spyOn(console, 'error').mockImplementation(() => undefined);
    render(
      <WidgetBoundary title="Net revenue" span="wide" resetKeys={[]}>
        <LongerPeriodOffer />
      </WidgetBoundary>,
    );
    const offer = screen.getByRole('button', { name: 'Show 90 days' });
    offer.focus();
    fireEvent.click(offer);

    const retry = screen.getByRole('button', { name: 'Try again' });
    expect(screen.getByText('Could not show “Net revenue”.')).toBeTruthy();
    expect(screen.getByText('The rest of the dashboard still works.')).toBeTruthy();
    expect(retry.closest('[tabindex="-1"]')?.classList.contains(SPAN_CLASS.wide)).toBe(true);
    expect(document.activeElement).toBe(retry);
    quiet.mockRestore();
  });
});
