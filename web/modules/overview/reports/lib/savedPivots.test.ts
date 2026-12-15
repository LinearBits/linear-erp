import { describe, expect, it } from 'vitest';
import { buildPivot } from './pivot';
import type { PivotDimension } from './pivotCatalog';
import { pivotChart, seriesHue } from './pivotChart';
import {
  MAX_SAVED_PIVOTS,
  parseSavedPivots,
  pivotSearch,
  removePivot,
  sameSetup,
  savedPivotsKey,
  savePivot,
  serializeSavedPivots,
  setupFromParams,
  suggestPivotName,
  type PivotSetup,
} from './savedPivots';

const setup: PivotSetup = {
  entity: 'sales',
  rows: 'status',
  cols: '',
  measure: 'sum:total',
  period: '',
  view: 'chart',
};

let n = 0;
const id = () => `id-${++n}`;

describe('saved pivots', () => {
  it('keys the list by workspace and company', () => {
    expect(savedPivotsKey('t1', 'c1')).not.toBe(savedPivotsKey('t1', 'c2'));
    expect(savedPivotsKey('', '')).toBe('erp.reports.pivots.v1:-:-');
  });

  it('saves, replaces by name in any case, and forgets', () => {
    const first = savePivot([], 'Sales by status', setup, new Date('2026-11-01'), id);
    expect(first).toHaveLength(1);
    const second = savePivot(
      first,
      'Takings by month',
      { ...setup, rows: 'created_at:month' },
      new Date('2026-11-02'),
      id,
    );
    expect(second.map((p) => p.name)).toEqual(['Takings by month', 'Sales by status']);
    const replaced = savePivot(
      second,
      '  SALES BY STATUS ',
      { ...setup, view: 'table' },
      new Date('2026-11-03'),
      id,
    );
    expect(replaced).toHaveLength(2);
    expect(replaced[0]).toMatchObject({ id: first[0]!.id, name: 'SALES BY STATUS', view: 'table' });
    expect(removePivot(replaced, first[0]!.id).map((p) => p.name)).toEqual(['Takings by month']);
    expect(savePivot(replaced, '   ', setup, new Date(), id)).toEqual(replaced);
    expect(savePivot(replaced, 'x', { ...setup, entity: '' }, new Date(), id)).toEqual(replaced);
  });

  it('keeps the newest saves only', () => {
    let list = savePivot([], 'p0', setup, new Date(0), id);
    for (let i = 1; i <= MAX_SAVED_PIVOTS + 3; i++)
      list = savePivot(list, `p${i}`, setup, new Date(i * 1000), id);
    expect(list).toHaveLength(MAX_SAVED_PIVOTS);
    expect(list[0]!.name).toBe(`p${MAX_SAVED_PIVOTS + 3}`);
  });

  it('round-trips through storage and drops malformed entries', () => {
    const list = savePivot([], 'Mine', setup, new Date('2026-11-01'), id);
    expect(parseSavedPivots(serializeSavedPivots(list))).toEqual(list);
    expect(parseSavedPivots('nope')).toEqual([]);
    expect(parseSavedPivots('{"a":1}')).toEqual([]);
    const messy = JSON.stringify([
      { id: 'a', name: 'Ok', entity: 'sales', view: 'pie', savedAt: '2026-01-01' },
      { id: 'a', name: 'Dup', entity: 'sales' },
      { id: 'b', name: '', entity: 'sales' },
      { id: 'c', name: 'No entity' },
      null,
    ]);
    expect(parseSavedPivots(messy)).toEqual([
      {
        id: 'a',
        name: 'Ok',
        entity: 'sales',
        rows: '',
        cols: '',
        measure: '',
        period: '',
        view: 'table',
        savedAt: '2026-01-01',
      },
    ]);
  });

  it('turns a setup into the URL that reopens it, and back', () => {
    const search = pivotSearch(setup);
    expect(search).toBe('entity=sales&rows=status&measure=sum%3Atotal&view=chart');
    expect(sameSetup(setupFromParams(new URLSearchParams(search)), setup)).toBe(true);
    expect(sameSetup(setup, { ...setup, cols: 'payment_method' })).toBe(false);
    expect(pivotSearch({ ...setup, view: 'table' })).not.toContain('view');
  });

  it('suggests a readable name', () => {
    expect(suggestPivotName('Sales', 'Status', null)).toBe('Sales by Status');
    expect(suggestPivotName('Sales', 'Status', 'Month')).toBe('Sales by Status and Month');
  });
});

const status: PivotDimension = { id: 'status', field: 'status', label: 'Status', kind: 'enum' };
const method: PivotDimension = {
  id: 'payment_method',
  field: 'payment_method',
  label: 'Payment',
  kind: 'text',
};
const records = [
  { status: 'completed', payment_method: 'cash', total: 30 },
  { status: 'completed', payment_method: 'card', total: 70 },
  { status: 'refunded', payment_method: 'cash', total: -20 },
  { status: 'pending', payment_method: 'card', total: 10 },
];

describe('pivot chart', () => {
  it('draws one bar per group, scaled to the longest', () => {
    const table = buildPivot(records, status, null, { aggregate: 'sum', field: 'total' });
    const chart = pivotChart(table, false);
    expect(chart.stacked).toBe(false);
    expect(chart.bars.map((b) => [b.label, b.value])).toEqual([
      ['Completed', 100],
      ['Pending', 10],
      ['Refunded', -20],
    ]);
    expect(chart.bars[0]!.length).toBe(1);
    expect(chart.bars[2]!.length).toBeCloseTo(0.2);
    expect(chart.hasNegative).toBe(true);
    expect(chart.legend).toEqual([]);
  });

  it('stacks columns with one hue per column', () => {
    const table = buildPivot(records, status, method, { aggregate: 'sum', field: 'total' });
    const chart = pivotChart(table, false);
    expect(chart.stacked).toBe(true);
    expect(chart.legend.map((l) => l.label)).toEqual(table.cols.map((c) => c.label));
    const completed = chart.bars[0]!;
    expect(completed.parts.map((p) => p.value).sort((a, b) => a - b)).toEqual([30, 70]);
    expect(completed.parts.reduce((s, p) => s + p.share, 0)).toBeCloseTo(1);
    const cardIndex = table.cols.findIndex((c) => c.key === 'card');
    expect(completed.parts.find((p) => p.key === 'card')!.hue).toBe(seriesHue(cardIndex));
  });

  it('does not stack averages, and caps the bars', () => {
    const table = buildPivot(records, status, method, { aggregate: 'avg', field: 'total' });
    expect(pivotChart(table, true).stacked).toBe(false);
    const capped = pivotChart(table, true, 2);
    expect(capped.bars).toHaveLength(2);
    expect(capped.hiddenBars).toBe(1);
  });
});
