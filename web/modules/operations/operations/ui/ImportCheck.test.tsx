// @vitest-environment happy-dom
import { cleanup, render, screen } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { DEFAULT_ERP_PREFS, updateErpPrefs } from '@erp/hooks/useErpPrefs';
import { IMPORT_TARGETS } from '../lib/importCatalog';
import { ImportCheck } from './ImportCheck';

const CUSTOMERS = IMPORT_TARGETS.find((t) => t.id === 'customers');

afterEach(() => {
  cleanup();
  updateErpPrefs(() => DEFAULT_ERP_PREFS);
});

function renderCheck() {
  if (!CUSTOMERS) throw new Error('no customers target');
  render(
    <MemoryRouter>
      <ImportCheck
        target={CUSTOMERS}
        fileName="customers.csv"
        rowsInFile={3}
        mapping={{ full_name: 0 }}
        plan={{
          records: [{ full_name: 'Amira Hassan' }, { full_name: 'Omar Fathy' }],
          lines: [2, 3],
          issues: [{ line: 4, message: 'Name is empty.' }],
        }}
        onBack={vi.fn()}
        onStart={vi.fn()}
      />
    </MemoryRouter>,
  );
}

describe('ImportCheck', () => {
  it('keeps the file figures when summary tiles are hidden', () => {
    updateErpPrefs((p) => ({ ...p, showKpis: false }));
    renderCheck();
    expect(screen.getByText('Rows in file')).toBeTruthy();
    expect(screen.getByText('With problems')).toBeTruthy();
    expect(screen.queryByRole('button', { name: 'Show import check' })).toBeNull();
    expect(screen.getByRole('button', { name: 'Import 2 rows' })).toBeTruthy();
  });
});
