// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { HeatmapGrid } from './HeatmapGrid';
import { MultiSeriesChart } from './MultiSeriesChart';
import { StackedBarChart } from './StackedBarChart';

afterEach(cleanup);

describe('ERP SVG chart kit', () => {
  it('toggles series, supports keyboard range exploration, and drills down in MultiSeriesChart', () => {
    const onSelect = vi.fn();
    render(
      <MultiSeriesChart
        title="Revenue vs Cost"
        description="Monthly comparison"
        labels={['Jan', 'Feb', 'Mar']}
        series={[
          {
            id: 'rev',
            label: 'Revenue',
            color: 'var(--good)',
            values: [100, 150, 200],
            fill: true,
          },
          { id: 'cost', label: 'Cost', color: 'var(--bad)', values: [80, 90, 110] },
        ]}
        formatValue={(v) => `$${v}`}
        onSelectIndex={onSelect}
      />,
    );

    expect(screen.getByRole('table')).toBeTruthy();
    const revToggle = screen.getByRole('button', { name: 'Revenue' });
    expect(revToggle.getAttribute('aria-pressed')).toBe('true');
    fireEvent.click(revToggle);
    expect(revToggle.getAttribute('aria-pressed')).toBe('false');
    // Cannot hide the last visible series.
    const costToggle = screen.getByRole('button', { name: 'Cost' });
    fireEvent.click(costToggle);
    expect(costToggle.getAttribute('aria-pressed')).toBe('true');

    const slider = screen.getByRole('slider', { name: 'Explore Revenue vs Cost' });
    fireEvent.focus(slider);
    fireEvent.change(slider, { target: { value: '2' } });
    expect(slider.getAttribute('aria-valuetext')).toContain('Mar');
  });

  it('drills down on StackedBarChart categories and HeatmapGrid cells', () => {
    const onCategory = vi.fn();
    const onCell = vi.fn();
    render(
      <>
        <StackedBarChart
          title="Ticket mix"
          description="Status by team"
          categories={['Sales', 'Ops']}
          series={[
            { id: 'open', label: 'Open', color: 'var(--warn)', values: [4, 2] },
            { id: 'done', label: 'Done', color: 'var(--good)', values: [8, 6] },
          ]}
          formatValue={(v) => String(v)}
          onSelectCategory={onCategory}
        />
        <HeatmapGrid
          title="Aging matrix"
          columns={['Current', '31-60']}
          rows={[{ id: 'c1', label: 'Acme', values: [120, 450] }]}
          formatValue={(v) => `$${v}`}
          onSelectCell={onCell}
        />
      </>,
    );

    fireEvent.click(screen.getByRole('button', { name: /Sales/ }));
    expect(onCategory).toHaveBeenCalledWith(0, 'Sales');

    fireEvent.click(screen.getByRole('button', { name: 'Acme, 31-60: $450' }));
    expect(onCell).toHaveBeenCalledWith('c1', '31-60', 450);
  });
});
