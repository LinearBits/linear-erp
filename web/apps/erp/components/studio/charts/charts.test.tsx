/**
 * @vitest-environment happy-dom
 */
import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { DollarSignIcon } from 'lucide-react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { ChartHeader } from './ChartHeader';
import { ChartHighlightActions } from './ChartHighlightActions';
import { NoDataPlaceholder } from './NoDataPlaceholder';
import { SingleStat } from './SingleStat';
import { SparkBar } from './SparkBar';
import {
  getHighestCrossedThresholdZone,
  getThresholdZoneRuns,
  ThresholdZoneLine,
} from './ThresholdZoneLine';
import { resolveTimelinePeriod, TimelineChart } from './TimelineChart';

afterEach(cleanup);

describe('studio/charts components', () => {
  it('ChartHeader toggles bar/line mode and limit line', () => {
    const onStyle = vi.fn();
    const onMax = vi.fn();
    render(
      <ChartHeader
        title="Daily revenue"
        highlightedValue={4250}
        unit="USD"
        showNewBadge
        chartStyle="bar"
        onChartStyleChange={onStyle}
        showMaxValue={false}
        onToggleMaxValue={onMax}
        headerStats={[{ label: 'Errors', value: 2, tone: 'destructive' }]}
        thresholdWarning={{ label: 'Budget', tooltip: 'Exceeded daily cap' }}
      />,
    );

    expect(screen.getByText('Daily revenue')).toBeTruthy();
    expect(screen.getByText('New')).toBeTruthy();
    expect(screen.getByText('Threshold crossed')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'View as line chart' }));
    expect(onStyle).toHaveBeenCalledWith('line');
    fireEvent.click(screen.getByRole('button', { name: 'Show limit line' }));
    expect(onMax).toHaveBeenCalledWith(true);
  });

  it('SparkBar renders horizontal and vertical progressbars', () => {
    const { rerender } = render(
      <SparkBar value={75} max={100} labelBottom="Stock" labelTop="75%" />,
    );
    expect(screen.getByRole('progressbar').getAttribute('aria-valuenow')).toBe('75');

    rerender(<SparkBar type="vertical" value={25} max={50} ariaLabel="Load" />);
    expect(screen.getByRole('progressbar', { name: 'Load' }).getAttribute('aria-valuemax')).toBe(
      '50',
    );
  });

  it('SingleStat supports clickable drill-down action', () => {
    const onClick = vi.fn();
    render(
      <SingleStat
        icon={<DollarSignIcon />}
        label="Receivables"
        value="$12,400"
        onClick={onClick}
      />,
    );
    fireEvent.click(screen.getByRole('button', { name: /Receivables/i }));
    expect(onClick).toHaveBeenCalledOnce();
  });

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

  it('NoDataPlaceholder shows header and dashed empty status', () => {
    render(
      <NoDataPlaceholder
        attribute="Gross margin"
        message="No invoices in range"
        description="Pick another period"
        size="small"
      />,
    );
    expect(screen.getByText('Gross margin')).toBeTruthy();
    expect(screen.getByRole('status').textContent).toContain('No invoices in range');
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

  it('ThresholdZoneLine collapses runs, detects crossed zone, and renders SVG path', () => {
    const runs = getThresholdZoneRuns([[10, 20], [10, 20], null, [30, 50]]);
    expect(runs).toEqual([
      { startIndex: 0, endIndex: 1, lower: 10, upper: 20 },
      { startIndex: 3, endIndex: 3, lower: 30, upper: 50 },
    ]);
    const crossed = getHighestCrossedThresholdZone(
      [5, 12, 15, 25],
      [
        { runs: [{ startIndex: 0, endIndex: 3, lower: 10, upper: 20 }] },
        { runs: [{ startIndex: 0, endIndex: 3, lower: 30, upper: 40 }] },
      ],
    );
    expect(crossed).toBe(0);

    const { container } = render(
      <svg>
        <ThresholdZoneLine x={0} y={10} width={100} height={20} label="SLA cap" />
      </svg>,
    );
    expect(container.querySelector('path title')?.textContent).toBe('SLA cap');
  });
});
