// @vitest-environment happy-dom
import { act, cleanup, fireEvent, render, screen, within } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import type { ShareSettings } from '../lib/sharing';

const SETTINGS: ShareSettings = {
  visibility: 'private',
  members: [
    { userId: 'u1', name: 'Ana Ruiz', email: 'ana@example.com', role: 'editor', addedAt: '' },
    { userId: 'u2', name: 'Bo Chen', email: 'bo@example.com', role: 'viewer', addedAt: '' },
  ],
  linkEnabled: false,
  token: '',
  linkExpiresAt: '',
};

const mocks = vi.hoisted(() => ({
  getSharing: vi.fn(),
  addShareMember: vi.fn(),
  removeShareMember: vi.fn(),
  mayManage: true,
}));

vi.mock('@erp/hooks/useErpSession', () => ({
  useErpCan: () => (permission: string | undefined) =>
    permission !== 'workflows:manage' || mocks.mayManage,
}));

vi.mock('../lib/sharing', async (importOriginal) => ({
  ...(await importOriginal<typeof import('../lib/sharing')>()),
  getSharing: mocks.getSharing,
  addShareMember: mocks.addShareMember,
  removeShareMember: mocks.removeShareMember,
}));

import { ShareSheet } from './ShareSheet';

const WORKFLOW = { id: 'w1', name: 'Invoice reminders' };

/** Lets a read finish and the screen show it. */
const settle = () => act(() => new Promise<void>((done) => setTimeout(done, 5)));

async function renderSheet() {
  render(<ShareSheet workflow={WORKFLOW} onClose={() => undefined} />);
  await settle();
}

afterEach(() => {
  cleanup();
  mocks.getSharing.mockReset();
  mocks.addShareMember.mockReset();
  mocks.removeShareMember.mockReset();
  mocks.mayManage = true;
});

describe('ShareSheet', () => {
  it('shows who can see the workflow once the sharing is read', async () => {
    mocks.getSharing.mockResolvedValue(SETTINGS);
    await renderSheet();
    const people = screen.getByRole('list', { name: 'People with access' });
    expect(people.textContent).toContain('Ana Ruiz');
    expect(people.textContent).toContain('Bo Chen');
    const email = screen.getByRole('textbox', { name: 'Email of a workspace member' });
    expect(email.getAttribute('autocomplete')).toBe('off');
  });

  it('shows a failed read with a retry that reads again', async () => {
    mocks.getSharing.mockRejectedValueOnce(new Error('Offline')).mockResolvedValue(SETTINGS);
    await renderSheet();
    const alert = screen.getByRole('alert');
    expect(alert.textContent).toContain('The sharing could not be read');
    await act(async () => {
      fireEvent.click(within(alert).getByRole('button', { name: 'Try again' }));
    });
    await settle();
    expect(mocks.getSharing).toHaveBeenCalledTimes(2);
    expect(screen.getByRole('list', { name: 'People with access' })).toBeTruthy();
  });

  it('adds a person once, with the button busy while it saves', async () => {
    mocks.getSharing.mockResolvedValue(SETTINGS);
    let answer: (settings: ShareSettings) => void = () => undefined;
    mocks.addShareMember.mockReturnValue(
      new Promise<ShareSettings>((resolve) => {
        answer = resolve;
      }),
    );
    await renderSheet();
    const email = screen.getByRole('textbox', { name: 'Email of a workspace member' });
    fireEvent.change(email, { target: { value: 'cy@example.com' } });
    const add = screen.getByRole('button', { name: 'Add' });
    fireEvent.submit(add.closest('form')!);
    fireEvent.submit(add.closest('form')!);
    expect(mocks.addShareMember).toHaveBeenCalledTimes(1);
    expect(add.getAttribute('aria-busy')).toBe('true');
    await act(async () => {
      answer(SETTINGS);
    });
    await settle();
    expect(add.getAttribute('aria-busy')).toBeNull();
    expect((email as HTMLInputElement).value).toBe('');
  });

  it('keeps focus on Add while it saves, then returns it to the email field', async () => {
    mocks.getSharing.mockResolvedValue(SETTINGS);
    let answer: (settings: ShareSettings) => void = () => undefined;
    mocks.addShareMember.mockReturnValue(
      new Promise<ShareSettings>((resolve) => {
        answer = resolve;
      }),
    );
    await renderSheet();
    const email = screen.getByRole('textbox', { name: 'Email of a workspace member' });
    fireEvent.change(email, { target: { value: 'cy@example.com' } });
    const add = screen.getByRole('button', { name: 'Add' });
    add.focus();
    fireEvent.submit(add.closest('form')!);
    expect(mocks.addShareMember).toHaveBeenCalledTimes(1);
    expect(add.hasAttribute('disabled')).toBe(false);
    expect(add.getAttribute('aria-disabled')).toBe('true');
    expect(document.activeElement).toBe(add);
    await act(async () => {
      answer(SETTINGS);
    });
    await settle();
    expect(document.activeElement).toBe(email);
  });

  it('moves focus to the next person after one is removed', async () => {
    mocks.getSharing.mockResolvedValue(SETTINGS);
    mocks.removeShareMember.mockResolvedValue({ ...SETTINGS, members: [SETTINGS.members[1]!] });
    await renderSheet();
    const remove = screen.getByRole('button', { name: 'Remove Ana Ruiz' });
    remove.focus();
    await act(async () => {
      fireEvent.click(remove);
    });
    await settle();
    expect(mocks.removeShareMember).toHaveBeenCalledWith('w1', 'u1');
    expect(document.activeElement).toBe(screen.getByRole('button', { name: 'Remove Bo Chen' }));
  });

  it('shows what was saved, then reads afresh when it is opened again', async () => {
    mocks.getSharing.mockResolvedValueOnce(SETTINGS);
    mocks.removeShareMember.mockResolvedValue({ ...SETTINGS, members: [SETTINGS.members[1]!] });
    const view = render(<ShareSheet workflow={WORKFLOW} onClose={() => undefined} />);
    await settle();
    fireEvent.click(screen.getByRole('button', { name: 'Remove Ana Ruiz' }));
    await settle();
    expect(screen.queryByText('Ana Ruiz')).toBeNull();
    view.rerender(<ShareSheet workflow={null} onClose={() => undefined} />);
    await settle();
    mocks.getSharing.mockResolvedValueOnce({ ...SETTINGS, members: [] });
    view.rerender(<ShareSheet workflow={WORKFLOW} onClose={() => undefined} />);
    await settle();
    expect(mocks.getSharing).toHaveBeenCalledTimes(2);
    expect(screen.queryByText('Bo Chen')).toBeNull();
  });

  // The server refuses both to anyone without workflows:manage.
  it('offers making it public and its link only to a workflow manager', async () => {
    mocks.mayManage = false;
    mocks.getSharing.mockResolvedValue({ ...SETTINGS, visibility: 'public' });
    await renderSheet();
    const visibility = screen.getByRole('group', { name: 'Who can see it' });
    const publicOption = within(visibility).getByRole('button', { name: 'Anyone with the link' });
    expect(publicOption.hasAttribute('disabled')).toBe(true);
    expect(
      within(visibility)
        .getByRole('button', { name: 'Only people added' })
        .hasAttribute('disabled'),
    ).toBe(false);
    expect(screen.queryByRole('button', { name: 'Create link' })).toBeNull();
    expect(screen.getByText('Only a workflow manager can turn the link on.')).toBeTruthy();
  });

  it('starts empty for another workflow after an address was typed and dropped', async () => {
    mocks.getSharing.mockResolvedValue(SETTINGS);
    const close = vi.fn();
    const view = render(<ShareSheet workflow={WORKFLOW} onClose={close} />);
    await settle();
    fireEvent.change(screen.getByRole('textbox', { name: 'Email of a workspace member' }), {
      target: { value: 'cy@example.com' },
    });
    fireEvent.click(screen.getByRole('button', { name: 'Done' }));
    expect(close).not.toHaveBeenCalled();
    view.rerender(<ShareSheet workflow={{ id: 'w2', name: 'Payroll' }} onClose={close} />);
    await settle();
    expect(
      screen.getByRole<HTMLInputElement>('textbox', { name: 'Email of a workspace member' }).value,
    ).toBe('');
  });
});
