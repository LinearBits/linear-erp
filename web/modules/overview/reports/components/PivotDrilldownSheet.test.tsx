/**
 * @vitest-environment happy-dom
 */
import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, describe, expect, it } from 'vitest';
import { buildPivot, OTHER_KEY, pivotCellRecords } from '../lib/pivot';
import { PIVOT_ENTITIES } from '../lib/pivotCatalog';
import { PivotDrilldownSheet } from './PivotDrilldownSheet';

afterEach(cleanup);

describe('PivotDrilldownSheet & pivotCellRecords', () => {
  it('averages the chosen measure separately for each currency', () => {
    const entity = PIVOT_ENTITIES[0]!;
    render(
      <MemoryRouter>
        <PivotDrilldownSheet
          entity={entity}
          currency={undefined}
          measure={{ aggregate: 'avg', field: 'tax' }}
          onClose={() => undefined}
          selection={{
            rowKey: 'card',
            rowLabel: 'Card',
            colKey: null,
            colLabel: null,
            valueText: '12',
            records: [
              { id: 'r1', tax: 1, currency: 'USD' },
              { id: 'r2', tax: 3, currency: 'USD' },
              { id: 'r3', tax: 32, currency: 'EUR' },
            ],
          }}
        />
      </MemoryRouter>,
    );
    expect(screen.getByText(/Average shown/).textContent).toContain('$2.00 · €32.00');
    fireEvent.change(screen.getByLabelText('Filter drill-down records'), {
      target: { value: 'r2' },
    });
    expect(screen.getByText(/Average shown/).textContent).toContain('$3.00');
  });

  it('extracts exact cell records and filters them in the drilldown sheet', () => {
    const entity = PIVOT_ENTITIES[0]!;
    const rowDim = entity.dimensions[0]!;
    const colDim = entity.dimensions[1] ?? null;
    const records = [
      {
        id: 'r1',
        invoice_number: 'INV-101',
        status: 'paid',
        total: 120,
        currency: 'USD',
        created_at: '2026-12-01',
      },
      {
        id: 'r2',
        invoice_number: 'INV-102',
        status: 'paid',
        total: 80,
        currency: 'USD',
        created_at: '2026-12-02',
      },
      {
        id: 'r3',
        invoice_number: 'INV-103',
        status: 'draft',
        total: 50,
        currency: 'USD',
        created_at: '2026-12-03',
      },
    ];
    const table = buildPivot(records, rowDim, colDim, { aggregate: 'count', field: null });
    const visibleCols = new Set(table.cols.map((c) => c.key).filter((k) => k !== OTHER_KEY));
    const cellRows = pivotCellRecords(
      records,
      rowDim,
      colDim,
      table.rows[0]!.key,
      null,
      visibleCols,
    );
    expect(cellRows.length).toBeGreaterThan(0);

    render(
      <MemoryRouter>
        <PivotDrilldownSheet
          entity={entity}
          measure={{ aggregate: 'sum', field: 'total' }}
          currency="USD"
          onClose={() => undefined}
          selection={{
            rowKey: 'paid',
            rowLabel: 'Paid',
            colKey: '2026-12',
            colLabel: 'Dec 2026',
            valueText: '$200.00',
            records: records.slice(0, 2),
          }}
        />
      </MemoryRouter>,
    );

    expect(screen.getByText('Paid × Dec 2026')).toBeTruthy();
    expect(screen.getByText('INV-101')).toBeTruthy();
    expect(screen.getByText('INV-102')).toBeTruthy();

    fireEvent.change(screen.getByLabelText('Filter drill-down records'), {
      target: { value: '102' },
    });
    expect(screen.queryByText('INV-101')).toBeNull();
    expect(screen.getByText('INV-102')).toBeTruthy();
  });

  it('falls back to the company currency when a row currency is blank whitespace', () => {
    const entity = PIVOT_ENTITIES[0]!;
    render(
      <MemoryRouter>
        <PivotDrilldownSheet
          entity={entity}
          currency="USD"
          measure={{ aggregate: 'sum', field: 'total' }}
          onClose={() => undefined}
          selection={{
            rowKey: 'card',
            rowLabel: 'Card',
            colKey: null,
            colLabel: null,
            valueText: '$12.00',
            records: [
              { id: 'r1', total: 5, currency: '  ' },
              { id: 'r2', total: 7, currency: 'USD' },
            ],
          }}
        />
      </MemoryRouter>,
    );
    expect(screen.getByText(/Total shown/).textContent).toContain('$12.00');
  });
});
