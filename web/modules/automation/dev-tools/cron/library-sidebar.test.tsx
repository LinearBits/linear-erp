// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';

vi.mock('../shared/storage', async (importOriginal) => ({
  ...(await importOriginal<typeof import('../shared/storage')>()),
  syncDevToolsToCloud: vi.fn(),
}));

import LibrarySidebar from './library-sidebar';
import { storageKey } from '../shared/storage';

function renderLibrary(expression = '0 9 * * 1-5') {
  return render(
    <LibrarySidebar
      open
      onClose={() => undefined}
      expression={expression}
      valid
      recents={[]}
      canExport
      onApply={() => undefined}
      onShare={() => undefined}
      onDownloadIcs={() => undefined}
      onCopyRuns={() => undefined}
    />,
  );
}

describe('LibrarySidebar', () => {
  afterEach(() => {
    cleanup();
    window.localStorage.clear();
  });

  it('saves the schedule under its name when Enter is pressed', () => {
    renderLibrary();
    const name = screen.getByRole('textbox', { name: 'Name for the saved schedule' });
    fireEvent.change(name, { target: { value: 'Weekday standup' } });
    fireEvent.keyDown(name, { key: 'Enter' });
    expect(screen.getByRole('button', { name: 'Delete Weekday standup' })).toBeTruthy();
    expect((name as HTMLInputElement).value).toBe('');
    expect(JSON.parse(window.localStorage.getItem(storageKey('cron.saved')) ?? '[]')).toEqual([
      { name: 'Weekday standup', expr: '0 9 * * 1-5' },
    ]);
  });

  it('keeps focus in the saved list as schedules are deleted, then returns it to the name field', async () => {
    window.localStorage.setItem(
      storageKey('cron.saved'),
      JSON.stringify([
        { name: 'Nightly', expr: '0 2 * * *' },
        { name: 'Hourly', expr: '0 * * * *' },
      ]),
    );
    renderLibrary();
    const first = screen.getByRole('button', { name: 'Delete Nightly' });
    first.focus();
    fireEvent.click(first);
    await waitFor(() =>
      expect(document.activeElement).toBe(screen.getByRole('button', { name: 'Delete Hourly' })),
    );

    fireEvent.click(screen.getByRole('button', { name: 'Delete Hourly' }));
    await waitFor(() =>
      expect(document.activeElement).toBe(
        screen.getByRole('textbox', { name: 'Name for the saved schedule' }),
      ),
    );
    expect(screen.getByText(/Nothing saved yet/)).toBeTruthy();
  });
});
