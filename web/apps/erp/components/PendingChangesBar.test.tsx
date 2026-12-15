/**
 * @vitest-environment happy-dom
 */
import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { PendingChangesBar } from './PendingChangesBar';

afterEach(cleanup);

describe('PendingChangesBar', () => {
  it('hides at 0 changes, displays count when dirty, and binds Cmd/Ctrl+S', () => {
    const onSave = vi.fn();
    const onDiscard = vi.fn();
    const { rerender } = render(
      <PendingChangesBar count={0} onSave={onSave} onDiscard={onDiscard} />,
    );
    expect(screen.queryByRole('status')).toBeNull();

    rerender(<PendingChangesBar count={3} onSave={onSave} onDiscard={onDiscard} />);
    expect(screen.getByRole('status').textContent).toContain('3 unsaved changes');

    fireEvent.keyDown(window, { key: 's', ctrlKey: true });
    expect(onSave).toHaveBeenCalledTimes(1);

    fireEvent.click(screen.getByRole('button', { name: 'Discard' }));
    expect(onDiscard).toHaveBeenCalledTimes(1);
  });
});
