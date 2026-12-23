// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

const reload = vi.fn();
let failed = true;
let stored: Record<string, unknown>;

vi.mock('@erp-platform/api/useErpResource', () => ({
  invalidateErpResources: vi.fn(),
  useErpResource: (key: string | null) => ({
    data: key && !failed ? stored : undefined,
    error: key && failed ? 'Offline' : null,
    errorStatus: null,
    loading: false,
    updatedAt: null,
    reload,
  }),
}));

vi.mock('./ImportOutcome', () => ({
  ImportOutcome: ({ id }: { readonly id: string }) => <p>{`Outcome of ${id}`}</p>,
}));

import { ImportLogSheet } from './ImportLogSheet';

const RECORD = {
  id: 'imp-1',
  file_name: 'customers.csv',
  entity_label: 'Customers',
  error_log: '[{"line":4,"error":"Name is empty."}]',
};

beforeEach(() => {
  stored = RECORD;
});

afterEach(() => {
  cleanup();
  reload.mockClear();
  failed = true;
});

function renderSheet() {
  render(
    <MemoryRouter>
      <ImportLogSheet id="imp-1" onClose={vi.fn()} />
    </MemoryRouter>,
  );
}

describe('ImportLogSheet', () => {
  it('shows a failed log read as the compact row with a retry', () => {
    renderSheet();
    const alert = screen.getByRole('alert');
    expect(alert.textContent).toContain('Could not load the import. Offline');
    fireEvent.click(screen.getByRole('button', { name: 'Try again' }));
    expect(reload).toHaveBeenCalledTimes(1);
  });

  it('shows how an import went that the server ran', () => {
    failed = false;
    stored = { ...RECORD, entity: 'Customer', error_log: null };
    renderSheet();
    expect(screen.getByText('Outcome of imp-1')).toBeTruthy();
    expect(screen.getByRole('dialog', { name: /customers.csv/ })).toBeTruthy();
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
