/**
 * @vitest-environment happy-dom
 */
import { act, cleanup, fireEvent, render, screen, within } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { resetAccountCloudStorageForTests } from '@/lib/persistence/accountCloudStorage';
import { publishAccountSession, resetAccountSessionForTests } from '@/lib/session/accountSession';
import { EntityViewsMenu } from './EntityViewsMenu';

const STORAGE_KEY = 'erp:saved-views:v1';
const signIn = (id: string) => act(() => publishAccountSession({ id, anonymous: false }));

function toggleMenu() {
  fireEvent.click(screen.getByTitle('Saved views'));
}

function saveView(name: string) {
  toggleMenu();
  fireEvent.change(screen.getByPlaceholderText('Name this view'), { target: { value: name } });
  fireEvent.click(screen.getByRole('button', { name: 'Save' }));
}

function shownViews(): string[] {
  toggleMenu();
  const names = screen
    .queryAllByRole('button', { name: /^Delete the view / })
    .map((button) => button.getAttribute('aria-label')!.replace('Delete the view ', ''));
  toggleMenu();
  return names;
}

function stored(key: string) {
  const raw = window.localStorage.getItem(key);
  return raw === null ? null : (JSON.parse(raw) as Record<string, { name: string }[]>);
}

describe('EntityViewsMenu saved views', () => {
  beforeEach(() => {
    window.localStorage.clear();
    resetAccountSessionForTests();
    resetAccountCloudStorageForTests();
  });

  afterEach(() => {
    cleanup();
    resetAccountCloudStorageForTests();
    resetAccountSessionForTests();
  });

  const renderMenu = () =>
    render(<EntityViewsMenu surfaceKey="sales/orders" current="status=open" onApply={() => {}} />);

  it('keeps the saved-view subscription while the current filters change', () => {
    signIn('account-a');
    const additions = vi.spyOn(window, 'addEventListener');
    try {
      const { rerender } = renderMenu();
      const subscriptions = () =>
        additions.mock.calls.filter(([name]) => name === 'storage').length;
      const initial = subscriptions();
      expect(initial).toBeGreaterThan(0);
      for (const filter of ['paid', 'cancelled', 'open']) {
        rerender(<EntityViewsMenu surfaceKey="sales/orders" current={filter} onApply={() => {}} />);
      }
      expect(subscriptions()).toBe(initial);
    } finally {
      additions.mockRestore();
    }
  });

  it("keeps each account's saved views apart on a shared browser", () => {
    signIn('account-a');
    renderMenu();
    saveView('A private');
    expect(shownViews()).toEqual(['A private']);

    signIn('account-b');
    expect(shownViews()).toEqual([]);
    saveView('B private');
    expect(shownViews()).toEqual(['B private']);

    signIn('account-a');
    expect(shownViews()).toEqual(['A private']);
    expect(stored(STORAGE_KEY)).toBeNull();
  });

  it('carries guest views into the first sign-in and saves them under the account', () => {
    renderMenu();
    saveView('Guest view');

    signIn('account-a');
    expect(shownViews()).toEqual(['Guest view']);
    saveView('A view');
    expect(stored(`${STORAGE_KEY}@account-a`)?.['sales/orders']?.map((v) => v.name)).toEqual([
      'Guest view',
      'A view',
    ]);
    expect(stored(STORAGE_KEY)?.['sales/orders']?.map((v) => v.name)).toEqual(['Guest view']);
  });

  it('keeps focus inside the open menu after deleting a view', () => {
    renderMenu();
    saveView('First');
    saveView('Second');
    toggleMenu();
    const remove = screen.getByRole('button', { name: 'Delete the view First' });
    act(() => remove.focus());
    fireEvent.click(remove);
    const panel = document.querySelector<HTMLElement>('[data-erp-popup]');
    expect(panel?.contains(document.activeElement)).toBe(true);
    expect(document.activeElement).toBe(within(panel!).getByRole('button', { name: 'Second' }));
    const last = screen.getByRole('button', { name: 'Delete the view Second' });
    act(() => last.focus());
    fireEvent.click(last);
    expect(document.activeElement).toBe(screen.getByPlaceholderText('Name this view'));
  });

  it('renames a view without replacing its saved filters and rejects a duplicate name', () => {
    window.localStorage.setItem(
      STORAGE_KEY,
      JSON.stringify({
        'sales/orders': [
          { name: 'Pending', search: 'status=closed' },
          { name: 'Other', search: 'status=archived' },
        ],
      }),
    );
    renderMenu();
    toggleMenu();
    fireEvent.click(screen.getByRole('button', { name: 'Rename the view Pending' }));
    const input = screen.getByRole<HTMLInputElement>('textbox', { name: 'Rename this view' });
    expect(document.activeElement).toBe(input);
    fireEvent.change(input, { target: { value: 'Other' } });
    expect(screen.getByRole<HTMLButtonElement>('button', { name: 'Rename' }).disabled).toBe(true);
    fireEvent.change(input, { target: { value: 'Archived' } });
    fireEvent.click(screen.getByRole('button', { name: 'Rename' }));
    expect(stored(STORAGE_KEY)?.['sales/orders']?.[0]).toEqual({
      name: 'Archived',
      search: 'status=closed',
    });
  });

  it('undoes the last removal without affecting another account or reordering the remaining views', () => {
    signIn('account-a');
    renderMenu();
    saveView('First');
    saveView('Second');
    toggleMenu();
    fireEvent.click(screen.getByRole('button', { name: 'Delete the view First' }));
    expect(screen.queryByRole('button', { name: 'First' })).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: 'Undo' }));
    expect(
      stored(`${STORAGE_KEY}@account-a`)?.['sales/orders']?.map((entry) => entry.name),
    ).toEqual(['First', 'Second']);
    fireEvent.click(screen.getByRole('button', { name: 'Delete the view First' }));
    signIn('account-b');
    toggleMenu();
    expect(screen.queryByRole('button', { name: 'Undo' })).toBeNull();
  });

  it('shows the limit without evicting an existing view and allows explicit replacement', () => {
    const names = Array.from({ length: 12 }, (_, index) => `View ${index + 1}`);
    window.localStorage.setItem(
      STORAGE_KEY,
      JSON.stringify({
        'sales/orders': names.map((name) => ({ name, search: 'status=closed' })),
      }),
    );
    renderMenu();
    toggleMenu();
    const name = screen.getByPlaceholderText('Name this view');
    fireEvent.change(name, { target: { value: 'Another view' } });
    expect((screen.getByRole('button', { name: 'Save' }) as HTMLButtonElement).disabled).toBe(true);
    expect(screen.getByText(/12 saved views/i)).toBeTruthy();
    fireEvent.change(name, { target: { value: 'View 1' } });
    fireEvent.click(screen.getByRole('button', { name: 'Replace' }));
    expect(shownViews()).toEqual(names);
    expect(stored(STORAGE_KEY)?.['sales/orders']?.[0]).toEqual({
      name: 'View 1',
      search: 'status=open',
    });
  });
});
