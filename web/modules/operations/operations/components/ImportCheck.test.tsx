// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen, within } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { DEFAULT_ERP_PREFS, updateErpPrefs } from '@erp/hooks/useErpPrefs';
import { IMPORT_TARGETS } from '../lib/importCatalog';
import type { ImportRun } from '../lib/importRun';

vi.mock('@erp-platform/api/client', () => ({ callErpFunction: vi.fn() }));
vi.mock('@erp/hooks/useErpSession', () => ({ useErpCan: () => () => true }));

import { ImportCheck, type FileCheck } from './ImportCheck';

const CUSTOMERS = IMPORT_TARGETS.find((t) => t.id === 'customers')!;

const checked = (over: Partial<ImportRun> = {}): ImportRun => ({
  id: 'run-1',
  entity: 'Customer',
  entity_label: 'Customers',
  file_name: 'customers.csv',
  status: 'draft',
  on_match: 'skip',
  match_field: 'full_name',
  total: 4,
  counts: {
    unchecked: 0,
    to_create: 2,
    to_update: 0,
    created: 0,
    updated: 0,
    skipped: 1,
    refused: 1,
    undone: 0,
    kept: 0,
  },
  notes: [
    { line: 4, status: 'skipped', message: 'Line 2 has the same full name.' },
    { line: 5, status: 'refused', message: 'Name is empty.' },
  ],
  ignored_fields: [],
  can_undo: false,
  mine: true,
  ...over,
});

afterEach(() => {
  cleanup();
  updateErpPrefs(() => DEFAULT_ERP_PREFS);
});

function renderCheck(check: FileCheck, extra = 0) {
  render(
    <MemoryRouter>
      <ImportCheck
        target={CUSTOMERS}
        fileName="customers.csv"
        mapping={{ full_name: 0, credit_limit: 1 }}
        plan={{
          records: [
            { full_name: 'Amira Hassan', credit_limit: 5 },
            { full_name: 'Omar Fathy' },
            { full_name: 'Amira Hassan' },
            ...Array.from({ length: extra }, (_, i) => ({ full_name: `Extra ${i + 1}` })),
          ],
          lines: [2, 3, 4, ...Array.from({ length: extra }, (_, i) => i + 6)],
          issues: [{ line: 5, message: 'Name is empty.' }],
        }}
        check={check}
        starting={false}
        startError={null}
        onBack={vi.fn()}
        onRetry={vi.fn()}
        onStart={vi.fn()}
      />
    </MemoryRouter>,
  );
}

describe('ImportCheck', () => {
  it('pages checked rows with the original line numbers', () => {
    const run = checked({ total: 11 });
    renderCheck({ state: 'ready', run: { ...run, counts: { ...run.counts, to_create: 9 } } }, 7);
    fireEvent.click(screen.getByRole('button', { name: /next/i }));
    expect(screen.getByText('Extra 7')).toBeTruthy();
    expect(
      within(screen.getByRole('table', { name: 'Rows to import' })).getByText('12'),
    ).toBeTruthy();
  });
  it('keeps the file figures when summary tiles are hidden', () => {
    updateErpPrefs((p) => ({ ...p, showKpis: false }));
    renderCheck({ state: 'ready', run: checked() });
    expect(screen.getByText('Rows in file')).toBeTruthy();
    expect(screen.getByText('With problems')).toBeTruthy();
    expect(screen.queryByRole('button', { name: 'Show import check' })).toBeNull();
    expect(screen.getByRole('button', { name: 'Import 2 rows' })).toBeTruthy();
  });

  it('shows only the rows that go in, and why the others do not', () => {
    renderCheck({ state: 'ready', run: checked() });
    const rows = within(screen.getByRole('table', { name: 'Rows to import' })).getAllByRole('row');
    expect(rows.slice(1).map((r) => r.querySelector('td')?.textContent)).toEqual([
      'Amira Hassan',
      'Omar Fathy',
    ]);
    expect(screen.getByRole('table', { name: 'Rows left out' }).textContent).toContain(
      'Name is empty.',
    );
    expect(screen.getByRole('table', { name: 'Rows skipped' }).textContent).toContain('Line 2');
    expect(screen.queryByRole('table', { name: 'Records that change' })).toBeNull();
  });

  it('says which columns the role cannot fill in, and leaves them out', () => {
    renderCheck({ state: 'ready', run: checked({ ignored_fields: ['credit_limit'] }) });
    expect(screen.getByRole('note').textContent).toContain('cannot fill in Credit limit');
    expect(screen.queryByRole('columnheader', { name: 'Credit limit' })).toBeNull();
  });

  it('shows how far the check is, with no way to start yet', () => {
    renderCheck({ state: 'working', progress: { doing: 'checking', done: 1, total: 4 } });
    expect(screen.getByText('1 of 4 rows. Nothing is imported yet.')).toBeTruthy();
    expect(screen.queryByRole('button', { name: /^Import/ })).toBeNull();
  });
});
