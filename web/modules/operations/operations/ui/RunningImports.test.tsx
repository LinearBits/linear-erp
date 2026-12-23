// @vitest-environment happy-dom
import { act, cleanup, fireEvent, render, screen, within } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';
import type { ErpRecord } from '@erp/kit/entity';

vi.mock('@erp/hooks/useErpSession', () => ({
  useErpCan: () => () => true,
}));
vi.mock('@erp-platform/api/client', () => ({
  callErpFunction: vi.fn(() => Promise.resolve({})),
  updateEntity: vi.fn(() => Promise.resolve({})),
}));

import { callErpFunction, updateEntity } from '@erp-platform/api/client';
import { RunningImports } from './RunningImports';

const onOpen = vi.fn();

const row = (id: string): ErpRecord =>
  ({
    id,
    file_name: `${id}.csv`,
    entity_label: 'Customers',
    status: 'in_progress',
    total_records: 10,
    processed_records: 4,
    updated_at: new Date().toISOString(),
  }) as ErpRecord;

const stale = (id: string): ErpRecord =>
  ({ ...row(id), updated_at: new Date(Date.now() - 60 * 60 * 1000).toISOString() }) as ErpRecord;

afterEach(() => {
  cleanup();
  vi.clearAllMocks();
});

function view(running: readonly ErpRecord[], error: string | null = null) {
  return (
    <MemoryRouter>
      <RunningImports
        running={running}
        loading={false}
        error={error}
        onRetry={vi.fn()}
        onOpen={onOpen}
      />
    </MemoryRouter>
  );
}

describe('RunningImports', () => {
  it('says when the number running changes, and drops it once the read fails', () => {
    const { container, rerender } = render(view([row('a')]));
    const status = () => container.querySelector('p.sr-only[role="status"]');
    expect(status()?.textContent).toBe('');

    rerender(view([row('a'), row('b')]));
    expect(status()?.textContent).toBe('2 imports running now.');

    rerender(view([], 'Offline'));
    expect(status()?.textContent).toBe('');
    expect(screen.getByRole('alert').textContent).toContain('The running imports could not load');
  });

  it('keeps focus on the list once an import marked cancelled leaves it', async () => {
    const { rerender } = render(view([stale('a'), row('b')]));
    const trigger = screen.getByRole('button', { name: 'Mark cancelled' });
    trigger.focus();
    fireEvent.click(trigger);
    const dialog = screen.getByRole('alertdialog');
    expect(within(dialog).getByRole('button', { name: 'Leave it running' })).toBeTruthy();
    await act(async () => {
      fireEvent.click(within(dialog).getByRole('button', { name: 'Mark cancelled' }));
      await Promise.resolve();
    });
    (document.activeElement as HTMLElement | null)?.blur();

    rerender(view([row('b')]));
    expect(document.activeElement).toBe(screen.getByRole('list', { name: 'Running imports' }));
    expect(document.activeElement?.hasAttribute('data-erp-landing')).toBe(true);
  });

  it('lands on the way to start an import once the last running one is marked cancelled', async () => {
    const { rerender } = render(view([stale('a')]));
    const trigger = screen.getByRole('button', { name: 'Mark cancelled' });
    trigger.focus();
    fireEvent.click(trigger);
    await act(async () => {
      fireEvent.click(
        within(screen.getByRole('alertdialog')).getByRole('button', { name: 'Mark cancelled' }),
      );
      await Promise.resolve();
    });
    (document.activeElement as HTMLElement | null)?.blur();

    rerender(view([]));
    expect(document.activeElement).toBe(screen.getByRole('link', { name: 'Import a file' }));
  });

  it('stops an import the server runs through its own function', async () => {
    render(view([{ ...row('a'), entity: 'Customer' }]));
    fireEvent.click(screen.getByRole('button', { name: 'a.csv' }));
    expect(onOpen).toHaveBeenCalledWith(expect.objectContaining({ id: 'a' }));

    fireEvent.click(screen.getByRole('button', { name: 'Stop' }));
    const dialog = screen.getByRole('alertdialog');
    expect(dialog.textContent).toContain('Stop a.csv?');
    await act(async () => {
      fireEvent.click(within(dialog).getByRole('button', { name: 'Stop import' }));
      await Promise.resolve();
    });
    expect(callErpFunction).toHaveBeenCalledWith('cancelImport', { id: 'a' });
    expect(updateEntity).not.toHaveBeenCalled();
  });

  it('offers no stop while an import is being undone', () => {
    render(view([{ ...row('a'), entity: 'Customer', status: 'rolling_back' }]));
    expect(screen.queryByRole('button', { name: 'Stop' })).toBeNull();
    expect(screen.getByText('Undoing')).toBeTruthy();
  });

  it('leaves focus alone when the cancel was not confirmed', () => {
    const { rerender } = render(view([stale('a'), row('b')]));
    const trigger = screen.getByRole('button', { name: 'Mark cancelled' });
    trigger.focus();
    fireEvent.click(trigger);
    fireEvent.click(
      within(screen.getByRole('alertdialog')).getByRole('button', { name: 'Leave it running' }),
    );
    const elsewhere = document.createElement('button');
    document.body.append(elsewhere);
    elsewhere.focus();

    rerender(view([row('b')]));
    expect(document.activeElement).toBe(elsewhere);
    elsewhere.remove();
  });
});
