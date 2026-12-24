// @vitest-environment happy-dom
import { cleanup, render, screen } from '@testing-library/react';
import { afterEach, expect, it, vi } from 'vitest';
import { SaveBar } from './SettingsParts';
import { SettingRow, SettingRows } from './SettingRows';

afterEach(cleanup);

it('names the control by the label on its left and ties its help and error to it', () => {
  render(
    <SettingRows framed>
      <SettingRow label="Minutes" hint="How long a cart is held." error="Enter 1 or more.">
        {(id) => <input id={id} defaultValue="0" />}
      </SettingRow>
    </SettingRows>,
  );
  const control = screen.getByLabelText('Minutes');
  const row = control.closest<HTMLElement>('[data-slot="form-item-layout"]')!;
  expect(row.dataset['layout']).toBe('horizontal');
  expect(row.firstElementChild!.contains(control)).toBe(false);
  expect(control.closest('[data-slot="form-card-content"]')).not.toBeNull();
  expect(control.getAttribute('aria-invalid')).toBe('true');
  const about = control.getAttribute('aria-describedby')!.split(' ');
  expect(about.map((id) => document.getElementById(id)?.textContent)).toEqual([
    'How long a cart is held.',
    'Enter 1 or more.',
  ]);
});

it('keeps Save off and hides Discard until something changes', () => {
  const bar = (dirty: boolean) => (
    <form>
      <SaveBar dirty={dirty} saving={false} saveLabel="Save rules" onDiscard={vi.fn()} />
    </form>
  );
  const { rerender } = render(bar(false));
  expect(screen.getByRole('button', { name: 'Save rules' })).toHaveProperty('disabled', true);
  expect(screen.queryByRole('button', { name: 'Discard changes' })).toBeNull();

  rerender(bar(true));
  const save = document.querySelector<HTMLButtonElement>('button[type="submit"]')!;
  expect(save.disabled).toBe(false);
  expect(screen.getByRole('button', { name: 'Discard changes' })).toBeTruthy();
});
