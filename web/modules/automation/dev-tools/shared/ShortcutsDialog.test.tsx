// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { ShortcutsDialog } from './ShortcutsDialog';

const SHORTCUTS = [
  ['K', 'Command palette'],
  ['?', 'Toggle this panel'],
] as const;

describe('ShortcutsDialog', () => {
  afterEach(cleanup);

  it('takes focus when it opens, lists every shortcut, and closes on Escape', () => {
    const onClose = vi.fn();
    render(<ShortcutsDialog open onClose={onClose} shortcuts={SHORTCUTS} />);
    const dialog = screen.getByRole('dialog', { name: 'Keyboard shortcuts' });
    expect(dialog.getAttribute('aria-modal')).toBe('true');
    expect(document.activeElement).toBe(screen.getByRole('button', { name: 'Close shortcuts' }));
    expect(screen.getByText('Command palette')).toBeTruthy();
    expect(screen.getByText('Toggle this panel')).toBeTruthy();

    fireEvent.keyDown(document.activeElement as HTMLElement, { key: 'Escape' });
    expect(onClose).toHaveBeenCalled();
  });

  it('renders nothing while closed', () => {
    render(<ShortcutsDialog open={false} onClose={() => undefined} shortcuts={SHORTCUTS} />);
    expect(screen.queryByRole('dialog')).toBeNull();
  });
});
