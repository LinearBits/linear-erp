// @vitest-environment happy-dom
import { readFileSync } from 'node:fs';
import { URL as FileURL } from 'node:url';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { cleanup, fireEvent, render, screen, within } from '@testing-library/react';
import { ErpDialog, ErpDialogCancel } from './ErpDialog';

afterEach(cleanup);

describe('ErpDialog', () => {
  it('limits header actions without narrowing the title when saving hides the close button', () => {
    render(<style>{readFileSync(new FileURL('./erpDialogs.css', import.meta.url), 'utf8')}</style>);
    const onClose = vi.fn();
    const form = (busy: boolean) => (
      <ErpDialog open busy={busy} title="Create purchase order" onClose={onClose}>
        <p>Order details</p>
      </ErpDialog>
    );
    const { rerender } = render(form(false));
    const dialog = within(screen.getByRole('dialog'));
    const close = dialog.getByRole('button', { name: 'Close dialog' });
    expect(getComputedStyle(close.parentElement!).getPropertyValue('max-inline-size')).toBe('60%');

    rerender(form(true));
    expect(dialog.queryByRole('button', { name: 'Close dialog' })).toBeNull();
    const title = dialog.getByRole('heading', { name: 'Create purchase order' });
    expect(getComputedStyle(title.parentElement!).getPropertyValue('max-inline-size')).not.toBe(
      '60%',
    );
  });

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
