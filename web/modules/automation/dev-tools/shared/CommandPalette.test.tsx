// @vitest-environment happy-dom
import { useState } from 'react';
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { CommandPalette, type Command } from './CommandPalette';

describe('CommandPalette', () => {
  afterEach(cleanup);

  it('wires the search combobox to its options and runs the active one on Enter', () => {
    const run = vi.fn();
    const onClose = vi.fn();
    const commands: Command[] = [
      { id: 'now', group: 'Time', label: 'Jump to now', run: () => undefined },
      { id: 'copy', group: 'Copy', label: 'Copy ISO 8601', run },
    ];
    render(<CommandPalette open onClose={onClose} commands={commands} />);
    const input = screen.getByRole('combobox', { name: 'Search commands' });
    const listbox = screen.getByRole('listbox', { name: 'Commands' });
    expect(input.getAttribute('aria-controls')).toBe(listbox.id);
    expect(input.getAttribute('aria-activedescendant')).toBe('cmd-now');

    fireEvent.keyDown(input, { key: 'ArrowDown' });
    expect(input.getAttribute('aria-activedescendant')).toBe('cmd-copy');
    fireEvent.keyDown(input, { key: 'Enter' });
    expect(onClose).toHaveBeenCalledTimes(1);
    expect(run).toHaveBeenCalledTimes(1);
  });

  it('says when a search hides every command and clears back to the full list', async () => {
    const commands: Command[] = [
      { id: 'now', group: 'Time', label: 'Jump to now', run: () => undefined },
      { id: 'copy', group: 'Copy', label: 'Copy ISO 8601', run: () => undefined },
    ];
    render(<CommandPalette open onClose={() => undefined} commands={commands} />);
    const input = screen.getByRole('combobox', { name: 'Search commands' });
    fireEvent.change(input, { target: { value: 'zzqx' } });
    expect(screen.queryAllByRole('option')).toHaveLength(0);
    expect(screen.getByText('No matching commands')).toBeTruthy();
    expect(screen.getByText(/Try another word/)).toBeTruthy();
    expect(input.getAttribute('aria-activedescendant')).toBeNull();

    fireEvent.click(screen.getByRole('button', { name: 'Clear search' }));
    expect(screen.getAllByRole('option')).toHaveLength(2);
    expect((input as HTMLInputElement).value).toBe('');
    expect(input.getAttribute('aria-activedescendant')).toBe('cmd-now');
    await waitFor(() => expect(document.activeElement).toBe(input));
  });

  it('lets Tab reach Clear search when nothing matches, and keeps Tab inside the palette', async () => {
    const commands: Command[] = [
      { id: 'now', group: 'Time', label: 'Jump to now', run: () => undefined },
    ];
    render(<CommandPalette open onClose={() => undefined} commands={commands} />);
    const input = screen.getByRole('combobox', { name: 'Search commands' });
    await waitFor(() => expect(document.activeElement).toBe(input));

    fireEvent.keyDown(input, { key: 'Tab' });
    expect(document.activeElement).toBe(input);

    fireEvent.change(input, { target: { value: 'zzqx' } });
    const clear = screen.getByRole('button', { name: 'Clear search' });
    fireEvent.keyDown(input, { key: 'Tab' });
    expect(document.activeElement).toBe(clear);
    fireEvent.keyDown(clear, { key: 'Tab' });
    expect(document.activeElement).toBe(input);
    fireEvent.keyDown(input, { key: 'Tab', shiftKey: true });
    expect(document.activeElement).toBe(clear);

    fireEvent.click(clear);
    expect(screen.getAllByRole('option')).toHaveLength(1);
    await waitFor(() => expect(document.activeElement).toBe(input));
  });

  it('returns focus to the control that opened it', async () => {
    const commands: Command[] = [
      { id: 'now', group: 'Time', label: 'Jump to now', run: () => undefined },
    ];
    function Board() {
      const [open, setOpen] = useState(false);
      return (
        <>
          <button tabIndex={0} type="button" onClick={() => setOpen(true)}>
            Open command palette
          </button>
          <CommandPalette open={open} onClose={() => setOpen(false)} commands={commands} />
        </>
      );
    }
    render(<Board />);
    const opener = screen.getByRole('button', { name: 'Open command palette' });
    opener.focus();
    fireEvent.click(opener);
    const input = screen.getByRole('combobox', { name: 'Search commands' });
    await waitFor(() => expect(document.activeElement).toBe(input));

    fireEvent.keyDown(input, { key: 'Escape' });
    expect(screen.queryByRole('dialog')).toBeNull();
    expect(document.activeElement).toBe(opener);
  });

  it('starts every opening with an empty search', () => {
    const commands: Command[] = [
      { id: 'now', group: 'Time', label: 'Jump to now', run: () => undefined },
    ];
    const { rerender } = render(
      <CommandPalette open onClose={() => undefined} commands={commands} />,
    );
    fireEvent.change(screen.getByRole('combobox', { name: 'Search commands' }), {
      target: { value: 'jump' },
    });
    rerender(<CommandPalette open={false} onClose={() => undefined} commands={commands} />);
    expect(screen.queryByRole('dialog')).toBeNull();
    rerender(<CommandPalette open onClose={() => undefined} commands={commands} />);
    expect(
      (screen.getByRole('combobox', { name: 'Search commands' }) as HTMLInputElement).value,
    ).toBe('');
  });
});
