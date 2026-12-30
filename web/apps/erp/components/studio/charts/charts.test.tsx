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

  it('keeps keyboard focus and nearest selected intervals during live updates', () => {
    const base = Date.UTC(2026, 11, 30, 12);
    const buckets = (offset: number) =>
      [0, 15000, 30000, 45000].map((delta) => ({
        timestamp: base + offset + delta,
        success: 1,
      }));
    const apply = vi.fn();
    const ui = render(<TimelineChart data={buckets(0)} onSelectRange={apply} />);
    fireEvent.click(screen.getByText('Choose timeline range'));
    const start = screen.getByLabelText('First interval') as HTMLSelectElement;
    const end = screen.getByLabelText('Last interval') as HTMLSelectElement;
    expect(new Set(Array.from(start.options, (option) => option.text)).size).toBe(4);
    fireEvent.change(start, { target: { value: String(base + 15000) } });
    fireEvent.change(end, { target: { value: String(base + 30000) } });
    end.focus();
    ui.rerender(<TimelineChart data={buckets(3000)} onSelectRange={apply} />);
    expect(document.activeElement).toBe(end);
    expect(start.value).toBe(String(base + 18000));
    expect(end.value).toBe(String(base + 33000));
    fireEvent.click(screen.getByRole('button', { name: 'Apply range' }));
    expect(apply).toHaveBeenCalledWith(base + 18000, base + 33000);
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
