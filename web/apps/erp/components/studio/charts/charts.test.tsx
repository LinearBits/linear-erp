/**
 * @vitest-environment happy-dom
 */
import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { ChartHighlightActions } from './ChartHighlightActions';
import { resolveTimelinePeriod, TimelineChart } from './TimelineChart';

afterEach(cleanup);

describe('studio/charts components', () => {
  it('TimelineChart classifies periods, renders buckets, and selects range', () => {
    expect(resolveTimelinePeriod(5 * 60_000)).toBe('10m');
    expect(resolveTimelinePeriod(3 * 60 * 60_000)).toBe('1d');
    expect(resolveTimelinePeriod(3 * 24 * 60 * 60_000)).toBe('1w');
    expect(resolveTimelinePeriod(20 * 24 * 60 * 60_000)).toBe('1mo');

    const onSelectRange = vi.fn();
    render(
      <TimelineChart
        data={[
          { timestamp: 1_700_000_000_000, success: 10, warning: 1, error: 0 },
          { timestamp: 1_700_000_060_000, success: 8, warning: 0, error: 2 },
        ]}
        onSelectRange={onSelectRange}
      />,
    );
    const items = screen.getAllByRole('listitem');
    fireEvent.pointerDown(items[0]!);
    fireEvent.pointerEnter(items[1]!);
    fireEvent.pointerUp(items[1]!);
    expect(onSelectRange).toHaveBeenCalledWith(1_700_000_000_000, 1_700_000_060_000);
  });

  it('ChartHighlightActions runs toolbar actions and clears selection', () => {
    const onSelect = vi.fn();
    const onClear = vi.fn();
    render(
      <ChartHighlightActions
        start="Dec 1"
        end="Dec 7"
        onClear={onClear}
        actions={[{ id: 'zoom', label: 'Zoom in', onSelect }]}
      />,
    );
    fireEvent.click(screen.getByRole('button', { name: 'Zoom in' }));
    expect(onSelect).toHaveBeenCalledOnce();
    fireEvent.click(screen.getByRole('button', { name: 'Clear selected range' }));
    expect(onClear).toHaveBeenCalledOnce();
  });
});
