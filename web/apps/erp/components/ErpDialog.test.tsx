// @vitest-environment happy-dom
import { afterEach, describe, expect, it, vi } from 'vitest';
import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { ErpDialog, ErpDialogCancel } from './ErpDialog';

afterEach(cleanup);

describe('ErpDialog', () => {
  it('portals with data-erp-hue and renders header, body, and cancel footer', () => {
    const onClose = vi.fn();
    render(
      <ErpDialog
        open
        hue="emerald"
        title="Quick Action"
        subtitle="Compact dialog test"
        onClose={onClose}
        footer={<ErpDialogCancel>Close now</ErpDialogCancel>}
      >
        <p>Dialog content</p>
      </ErpDialog>,
    );

    const dialog = screen.getByRole('dialog', { name: 'Quick Action' });
    expect(dialog).toBeTruthy();
    expect(screen.getByRole('dialog', { description: 'Compact dialog test' })).toBe(dialog);
    expect(dialog.querySelector('[data-erp-hue="emerald"]')).toBeTruthy();
    expect(screen.getByText('Dialog content')).toBeTruthy();

    fireEvent.click(screen.getByRole('button', { name: 'Close now' }));
    expect(onClose).toHaveBeenCalledTimes(1);
  });
});
