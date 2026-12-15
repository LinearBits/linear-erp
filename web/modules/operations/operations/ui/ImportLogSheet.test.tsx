// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';
import type { ErpRecord } from '@erp/kit/entity';

const reload = vi.fn();
let failed = true;

vi.mock('@erp-platform/api/useErpResource', () => ({
  invalidateErpResources: vi.fn(),
  useErpResource: (key: string | null) => ({
    data:
      key && !failed
        ? { id: 'imp-1', error_log: '[{"line":4,"error":"Name is empty."}]' }
        : undefined,
    error: key && failed ? 'Offline' : null,
    errorStatus: null,
    loading: false,
    updatedAt: null,
    reload,
  }),
}));

import { ImportLogSheet } from './ImportLogSheet';

const RECORD = { id: 'imp-1', file_name: 'customers.csv', entity_label: 'Customers' } as ErpRecord;

afterEach(() => {
  cleanup();
  reload.mockClear();
  failed = true;
});

function renderSheet() {
  render(
    <MemoryRouter>
      <ImportLogSheet record={RECORD} onClose={vi.fn()} />
    </MemoryRouter>,
  );
}

describe('ImportLogSheet', () => {
  it('shows a failed log read as the compact row with a retry', () => {
    renderSheet();
    const alert = screen.getByRole('alert');
    expect(alert.textContent).toContain('Could not load the log. Offline');
    fireEvent.click(screen.getByRole('button', { name: 'Try again' }));
    expect(reload).toHaveBeenCalledTimes(1);
  });

  it('lists the rows left out once the log loads', () => {
    failed = false;
    renderSheet();
    expect(screen.queryByRole('alert')).toBeNull();
    const list = screen.getByRole('list', { name: 'Rows left out' });
    expect(list.textContent).toContain('Line 4');
    expect(list.textContent).toContain('Name is empty.');
  });
});
