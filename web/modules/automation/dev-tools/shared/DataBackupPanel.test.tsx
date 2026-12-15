// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen, within } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { DataBackupPanel, isPlainObject, type BackupSectionSpec } from './SidebarShell';
import { syncDevToolsToCloud } from './storage';

vi.mock('./storage', async (importOriginal) => ({
  ...(await importOriginal<typeof import('./storage')>()),
  syncDevToolsToCloud: vi.fn(),
}));

const sections: BackupSectionSpec[] = [
  {
    backupKey: 'prefs',
    storageKey: 'test.prefs',
    sanitize: (value) => (isPlainObject(value) ? value : undefined),
  },
];

function renderPanel() {
  return render(
    <DataBackupPanel
      sections={sections}
      downloadPrefix="test"
      description="Backups stay in this browser."
      confirmImportMessage="It overwrites your current data."
      confirmClearMessage="This can't be undone."
      invalidBackupMessage="That file isn't a valid backup."
      onClose={() => undefined}
    />,
  );
}

describe('DataBackupPanel', () => {
  afterEach(() => {
    cleanup();
    window.localStorage.clear();
  });

  it('asks before resetting and keeps the data when cancelled', () => {
    window.localStorage.setItem('test.prefs', '{"a":1}');
    renderPanel();
    fireEvent.click(screen.getByRole('button', { name: /Reset all data/ }));

    const dialog = screen.getByRole('alertdialog', { name: 'Reset all data?' });
    expect(within(dialog).getByText("This can't be undone.")).toBeTruthy();
    fireEvent.click(within(dialog).getByRole('button', { name: 'Cancel' }));

    expect(screen.queryByRole('alertdialog')).toBeNull();
    expect(window.localStorage.getItem('test.prefs')).toBe('{"a":1}');
  });

  it('pushes the reset to the cloud copy before reloading, so hydration cannot restore it', () => {
    vi.useFakeTimers();
    window.localStorage.setItem('test.prefs', '{"a":1}');
    const storedAtSync: (string | null)[] = [];
    vi.mocked(syncDevToolsToCloud).mockImplementation(() => {
      storedAtSync.push(window.localStorage.getItem('test.prefs'));
    });
    try {
      renderPanel();
      fireEvent.click(screen.getByRole('button', { name: /Reset all data/ }));
      const dialog = screen.getByRole('alertdialog', { name: 'Reset all data?' });
      fireEvent.click(within(dialog).getByRole('button', { name: 'Reset all data' }));
      expect(storedAtSync).toEqual([null]);
    } finally {
      cleanup();
      vi.useRealTimers();
    }
  });

  it('reads a chosen backup only after the import is confirmed', async () => {
    const { container } = renderPanel();
    const input = container.querySelector<HTMLInputElement>('input[type="file"]');
    expect(input).not.toBeNull();
    const file = new File(['not json'], 'backup.json', { type: 'application/json' });
    fireEvent.change(input as HTMLInputElement, { target: { files: [file] } });

    const dialog = screen.getByRole('alertdialog', { name: 'Import this backup?' });
    expect(screen.queryByText("That file isn't a valid backup.")).toBeNull();
    fireEvent.click(within(dialog).getByRole('button', { name: 'Import backup' }));

    const status = await screen.findByText("That file isn't a valid backup.");
    expect(status.getAttribute('role')).toBe('status');
    expect(screen.queryByRole('alertdialog')).toBeNull();
  });
});
