// @vitest-environment happy-dom
import { cleanup, render, screen } from '@testing-library/react';
import { afterEach, describe, expect, it } from 'vitest';
import type { PlanSeries } from '../lib/budgetGrid';
import { PlanSummary } from './PlanSummary';

afterEach(cleanup);

function gapTile(budget: number, projected: number, overIsBad: boolean) {
  const series: PlanSeries = { points: [], budget, actualToDate: 0, projected, runRate: 0 };
  render(
    <PlanSummary
      loading={false}
      busy={false}
      budgeted={budget}
      accounts={1}
      lines={1}
      series={series}
      actualsReady
      reachedLabel="Mar"
      overIsBad={overIsBad}
      money={(value) => value.toFixed(2)}
    />,
  );
  const tiles = [...document.querySelectorAll('[data-tone]')];
  const tile = tiles[tiles.length - 1];
  cleanup();
  return { text: tile?.textContent ?? '', tone: tile?.getAttribute('data-tone') };
}

describe('PlanSummary', () => {
  it('reads a projection that lands on the budget as on budget, for costs and revenue', () => {
    for (const overIsBad of [true, false]) {
      const tile = gapTile(1200, 1200, overIsBad);
      expect(tile.text).toContain('Projected on budget');
      expect(tile.tone).toBe('good');
    }
  });

  it('colours a gap by whether it helps: costs under and revenue over are good', () => {
    expect(gapTile(1200, 1000, true).tone).toBe('good');
    expect(gapTile(1200, 1500, true).tone).toBe('bad');
    expect(gapTile(1200, 1000, false).tone).toBe('bad');
    expect(gapTile(1200, 1500, false).tone).toBe('good');
    expect(screen.queryByText('Projected on budget')).toBeNull();
  });
});
