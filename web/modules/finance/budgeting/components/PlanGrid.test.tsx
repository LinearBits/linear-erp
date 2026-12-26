// @vitest-environment happy-dom
import { cleanup, render, screen } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, describe, expect, it } from 'vitest';
import { buildBudgetGrid, yearMonths } from '../lib/budgetGrid';
import { PlanGrid } from './PlanGrid';

afterEach(cleanup);

const MONTHS = yearMonths(2026);

function renderGrid(saving: (accountId: string, monthKey: string) => boolean) {
  render(
    <MemoryRouter>
      <PlanGrid
        year={2026}
        months={MONTHS}
        rows={buildBudgetGrid([], 'b1', 2026, ['rent']).rows}
        currentMonth="2026-03"
        accountLabel={() => '6100 Rent'}
        spendsAgainstBudget={() => true}
        money={String}
        compactMoney={String}
        editableFor={() => true}
        canSpread
        isSaving={saving}
        onCommit={() => undefined}
        onSpread={() => undefined}
        actuals={null}
      />
    </MemoryRouter>,
  );
  return screen.getByRole<HTMLInputElement>('textbox', {
    name: '6100 Rent, whole year (spread evenly)',
  });
}

describe('PlanGrid', () => {
  it('keeps the yearly total editable while nothing in its row saves', () => {
    expect(renderGrid(() => false).readOnly).toBe(false);
  });

  it('makes the yearly total read only while a month of its row saves', () => {
    const jan = MONTHS[0]!.key;
    const year = renderGrid((_, monthKey) => monthKey === jan);
    expect(year.readOnly).toBe(true);
    expect(year.getAttribute('aria-busy')).toBe('true');
  });
});
