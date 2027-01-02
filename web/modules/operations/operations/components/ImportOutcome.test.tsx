// @vitest-environment happy-dom
import { act, cleanup, fireEvent, render, screen, within } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { ImportCounts, ImportRun } from '../lib/importRun';

const callErpFunction = vi.hoisted(() => vi.fn());
vi.mock('@erp-platform/api/client', () => ({ callErpFunction }));
let canEdit = true;
vi.mock('@erp/hooks/useErpSession', () => ({ useErpCan: () => () => canEdit }));

import { ImportOutcome } from './ImportOutcome';

const NONE: ImportCounts = {
  unchecked: 0,
  to_create: 0,
  to_update: 0,
  created: 0,
  updated: 0,
  skipped: 0,
  refused: 0,
  undone: 0,
  kept: 0,
};
let current: ImportRun;
let ids = 0;
let id = '';

const state = (over: Partial<ImportRun>, counts: Partial<ImportCounts>) => {
  current = {
    id,
    entity: 'Customer',
    entity_label: 'Customers',
    file_name: 'customers.csv',
    status: 'completed',
    on_match: 'add',
    total: 3,
    notes: [],
    ignored_fields: [],
    can_undo: false,
    mine: true,
    ...over,
    counts: { ...NONE, ...counts },
  };
};

beforeEach(() => {
  vi.useFakeTimers();
  id = `run-${++ids}`;
  canEdit = true;
  callErpFunction.mockImplementation(() => Promise.resolve(current));
});
afterEach(() => {
  cleanup();
  callErpFunction.mockReset();
  vi.useRealTimers();
});

const settle = (ms = 0) => act(() => vi.advanceTimersByTimeAsync(ms));

async function show() {
  render(
    <MemoryRouter>
      <ImportOutcome id={id} />
    </MemoryRouter>,
  );
  await settle();
}

describe('ImportOutcome', () => {
  it('follows a running import until it is finished', async () => {
    state({ status: 'in_progress' }, { created: 1, to_create: 2 });
    await show();
    expect(screen.getByText('1 of 3 rows done · 1 row added')).toBeTruthy();

    state({ can_undo: true, undo_until: '2027-01-21T10:00:00Z' }, { created: 2, refused: 1 });
    current = {
      ...current,
      status: 'partial',
      notes: [{ line: 4, status: 'refused', message: 'Email is used by another customer.' }],
    };
    await settle(1600);
    expect(screen.getByText('2 customers added')).toBeTruthy();
    expect(screen.getByText(/You can undo it until .*2027/)).toBeTruthy();
    expect(screen.getByRole('table', { name: 'Rows left out' }).textContent).toContain(
      'Email is used',
    );
    const reads = callErpFunction.mock.calls.length;
    await settle(6000);
    expect(callErpFunction.mock.calls.length).toBe(reads);
  });

  it('undoes an import once confirmed, and says what stays', async () => {
    state({ can_undo: true }, { created: 3 });
    await show();
    fireEvent.click(screen.getByRole('button', { name: 'Undo import' }));
    const dialog = screen.getByRole('alertdialog');
    expect(callErpFunction).not.toHaveBeenCalledWith('undoImport', { id });

    state({ status: 'rolling_back' }, { created: 3 });
    fireEvent.click(within(dialog).getByRole('button', { name: 'Undo import' }));
    await settle();
    expect(callErpFunction).toHaveBeenCalledWith('undoImport', { id });
    expect(screen.getByRole('region', { name: /Undoing/ })).toBeTruthy();
    expect(screen.queryByRole('button', { name: 'Stop' })).toBeNull();

    state({ status: 'rolled_back', can_undo: true }, { undone: 2, kept: 1 });
    current = {
      ...current,
      notes: [{ line: 3, status: 'kept', message: 'It is already used (sales orders).' }],
    };
    await settle(1600);
    expect(screen.getByText('2 customers taken back')).toBeTruthy();
    expect(screen.getByRole('table', { name: 'Records that stay' }).textContent).toContain(
      'already used',
    );
    expect(screen.getByRole('button', { name: 'Try the rest again' })).toBeTruthy();
  });

  it('lets only the person who started it go on with a stopped import', async () => {
    state({ status: 'cancelled', mine: false }, { created: 1, to_create: 2 });
    await show();
    expect(screen.getByText(/2 rows are still to come/)).toBeTruthy();
    expect(screen.queryByRole('button', { name: /Import the other/ })).toBeNull();

    cleanup();
    id = `run-${++ids}`;
    state({ status: 'cancelled' }, { created: 1, to_create: 2 });
    await show();
    fireEvent.click(screen.getByRole('button', { name: 'Import the other 2 rows' }));
    await settle();
    expect(callErpFunction).toHaveBeenCalledWith('startImport', { id });
  });

  it("offers no stop on somebody else's import without the right to change imports", async () => {
    canEdit = false;
    state({ status: 'in_progress', mine: false }, { to_create: 3 });
    await show();
    expect(screen.queryByRole('button', { name: 'Stop' })).toBeNull();
  });

  it('says why an undo was refused', async () => {
    state({ can_undo: true }, { created: 3 });
    await show();
    callErpFunction.mockRejectedValueOnce(new Error('The time to undo this import is over.'));
    fireEvent.click(screen.getByRole('button', { name: 'Undo import' }));
    fireEvent.click(
      within(screen.getByRole('alertdialog')).getByRole('button', { name: 'Undo import' }),
    );
    await settle();
    expect(screen.getByRole('alert').textContent).toContain('is over');
  });

  it('says so once the rows are no longer kept', async () => {
    state({}, {});
    await show();
    expect(screen.getByText(/is kept for 30 days/)).toBeTruthy();
    expect(screen.queryByRole('button', { name: 'Undo import' })).toBeNull();
  });

  it('disables competing step buttons while a move is in flight', async () => {
    let finish!: (value: ImportRun) => void;
    state({ status: 'cancelled', can_undo: true, mine: true }, { to_create: 2, created: 1 });
    await show();
    callErpFunction.mockImplementationOnce(
      () =>
        new Promise<ImportRun>((resolve) => {
          finish = resolve;
        }),
    );
    const resume = screen.getByRole<HTMLButtonElement>('button', {
      name: 'Import the other 2 rows',
    });
    const undo = screen.getByRole<HTMLButtonElement>('button', { name: 'Undo import' });
    fireEvent.click(resume);
    expect(undo.disabled).toBe(true);
    fireEvent.click(resume);
    expect(callErpFunction).toHaveBeenCalledTimes(2); // initial read + one startImport
    await act(async () => finish(current));
    await settle();
  });
});
