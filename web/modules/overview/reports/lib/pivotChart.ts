import type { ModuleHue } from '@linearbits/sdk';
import type { PivotTable } from './pivot';

/**
 * The pivot drawn as bars (linear-erp PivotChartPanel): one bar per row
 * group, scaled to the largest; with a column field each bar stacks its
 * columns, each column keeping one hue across bars. Averages do not add up,
 * so an average pivot with columns draws its row averages unstacked.
 */

const SERIES_HUES: readonly ModuleHue[] = [
  'indigo',
  'orange',
  'emerald',
  'violet',
  'sky',
  'rose',
  'amber',
  'teal',
  'fuchsia',
  'lime',
  'cyan',
  'slate',
];

export function seriesHue(index: number): ModuleHue {
  return SERIES_HUES[index % SERIES_HUES.length] ?? 'indigo';
}

interface PivotBarPart {
  readonly key: string;
  readonly label: string;
  readonly value: number;
  readonly hue: ModuleHue;
  /** Share of the bar's own length, 0–1. */
  readonly share: number;
}

interface PivotBar {
  readonly key: string;
  readonly label: string;
  readonly value: number;
  /** Length against the longest bar, 0–1. */
  readonly length: number;
  readonly parts: readonly PivotBarPart[];
  /** Index into the table's rows (for the drill-down). */
  readonly row: number;
}

export interface PivotChart {
  readonly bars: readonly PivotBar[];
  readonly legend: readonly {
    readonly key: string;
    readonly label: string;
    readonly hue: ModuleHue;
  }[];
  readonly stacked: boolean;
  /** Row groups past `maxBars`, left off the chart. */
  readonly hiddenBars: number;
  /** Some value is below zero: bars are drawn by size, the figure keeps its sign. */
  readonly hasNegative: boolean;
}

export function pivotChart(table: PivotTable, average: boolean, maxBars = 15): PivotChart {
  const stacked = table.cols.length > 1 && !average;
  const legend = stacked
    ? table.cols.map((c, i) => ({ key: c.key, label: c.label, hue: seriesHue(i) }))
    : [];
  const shown = table.rows.slice(0, maxBars);
  const values = shown.map((_, i) => table.rowTotals[i] ?? 0);
  const longest = Math.max(0, ...values.map(Math.abs));
  const hasNegative =
    values.some((v) => v < 0) ||
    (stacked && table.cells.slice(0, maxBars).some((row) => row.some((v) => v < 0)));
  const bars = shown.map((header, r): PivotBar => {
    const value = values[r] ?? 0;
    const cells = table.cells[r] ?? [];
    const size = stacked ? cells.reduce((sum, v) => sum + Math.abs(v), 0) : Math.abs(value);
    const parts: PivotBarPart[] = stacked
      ? cells
          .map((v, c) => ({
            key: table.cols[c]?.key ?? String(c),
            label: table.cols[c]?.label ?? '',
            value: v,
            hue: seriesHue(c),
            share: size > 0 ? Math.abs(v) / size : 0,
          }))
          .filter((p) => p.value !== 0)
      : [{ key: header.key, label: header.label, value, hue: seriesHue(0), share: 1 }];
    return {
      key: header.key,
      label: header.label,
      value,
      length: longest > 0 ? Math.abs(value) / longest : 0,
      parts,
      row: r,
    };
  });
  return {
    bars,
    legend,
    stacked,
    hiddenBars: Math.max(0, table.rows.length - maxBars),
    hasNegative,
  };
}
