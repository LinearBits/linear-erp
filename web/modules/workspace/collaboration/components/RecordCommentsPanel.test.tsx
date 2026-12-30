// @vitest-environment happy-dom
import { act, cleanup, fireEvent, render, screen, within } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { DEFAULT_ERP_PREFS, updateErpPrefs } from '@erp/hooks/useErpPrefs';

const comment = (id: string, content: string, minutes: number) => ({
  id,
  content,
  created_by_id: 'u1',
  user_name: 'Amira',
  created_at: new Date(Date.now() - minutes * 60_000).toISOString(),
});

const state: {
  comments: Record<string, unknown>[];
  loading: boolean;
  error: string | null;
  denied: string;
} = {
  comments: [],
  loading: false,
  error: null,
  denied: '',
};
const reloadComments = vi.fn();
const announce = vi.fn();
const createEntity = vi.fn(() => Promise.resolve({}));
const updateEntity = vi.fn(() => Promise.resolve({}));
const deleteEntity = vi.fn(() => Promise.resolve());

const teammates = [
  { id: 'u1', name: 'Amira', email: 'amira@example.com' },
  { id: 'u2', name: 'Omar Said', email: 'omar@example.com' },
];
const lookups: string[] = [];

vi.mock('@erp-platform/api/useErpResource', () => ({
  invalidateErpResources: vi.fn(),
  useErpResource: (key: string | null) =>
    key?.startsWith('collaboration:mention-members:')
      ? (lookups.push(key), { data: teammates, loading: false, error: null })
      : {
          data: { items: state.comments, total: state.comments.length },
          loading: state.loading,
          error: state.error,
          reload: reloadComments,
        },
}));
vi.mock('@erp-platform/api/client', () => ({
  listEntities: vi.fn(),
  createEntity: (...args: unknown[]) => createEntity(...(args as [])),
  updateEntity: (...args: unknown[]) => updateEntity(...(args as [])),
  deleteEntity: (...args: unknown[]) => deleteEntity(...(args as [])),
}));
vi.mock('@linearbits/sdk/ui', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@linearbits/sdk/ui')>()),
  announce: (...args: unknown[]) => announce(...args),
}));
vi.mock('@erp/hooks/useErpSession', () => ({
  useErpCan: () => (permission: string) => permission !== state.denied,
}));
vi.mock('@erp/hooks/useErpWorkspaces', () => ({
  useErpCurrentWorkspace: () => ({ erpUserId: 'u1' }),
}));

import { RecordCommentsPanel } from './RecordCommentsPanel';

afterEach(() => {
  cleanup();
  state.loading = false;
  state.error = null;
  state.denied = '';
  lookups.length = 0;
  reloadComments.mockClear();
  announce.mockClear();
  createEntity.mockClear();
  updateEntity.mockClear();
  deleteEntity.mockClear();
  updateErpPrefs(() => DEFAULT_ERP_PREFS);
});

const panel = (url = '/erp/collaboration/board') => (
  <MemoryRouter initialEntries={[url]}>
    <RecordCommentsPanel entityType="task" entityId="t1" embedded />
  </MemoryRouter>
);

const rowOf = (text: string) => screen.getByText(text).closest('li')!;

describe('RecordCommentsPanel', () => {
  it('finds loaded text, isolates pinned comments and narrows to the current author', () => {
    state.comments = [
      comment('1', 'Count stock', 5),
      {
        ...comment('2', 'Review total', 2),
        is_pinned: true,
        created_by_id: 'u2',
        user_name: 'Omar',
      },
    ];
    render(panel());
    fireEvent.change(screen.getByLabelText('Search loaded comments'), {
      target: { value: 'omar total' },
    });
    expect(screen.getByText('Review total')).toBeTruthy();
    expect(screen.queryByText('Count stock')).toBeNull();
    fireEvent.change(screen.getByLabelText('Search loaded comments'), { target: { value: '' } });
    fireEvent.change(screen.getByLabelText('Discussion filter'), { target: { value: 'pinned' } });
    expect(screen.queryByText('Count stock')).toBeNull();
    fireEvent.change(screen.getByLabelText('Discussion filter'), { target: { value: 'mine' } });
    expect(screen.getByText('Count stock')).toBeTruthy();
    expect(screen.queryByText('Review total')).toBeNull();
  });
  it('offers Delete only to an author the server lets delete', () => {
    state.comments = [
      comment('c1', 'Mine', 5),
      { ...comment('c2', 'Theirs', 9), created_by_id: 'u2' },
    ];
    render(panel());
    expect(within(rowOf('Mine')).getByRole('button', { name: 'Delete comment' })).toBeTruthy();
    expect(within(rowOf('Theirs')).queryByRole('button', { name: 'Delete comment' })).toBeNull();
    cleanup();

    state.denied = 'comment:delete';
    render(panel());
    expect(within(rowOf('Mine')).queryByRole('button', { name: 'Delete comment' })).toBeNull();
    expect(within(rowOf('Mine')).getByRole('button', { name: 'Edit comment' })).toBeTruthy();
  });

  it('never shows the author’s id in place of a name', () => {
    state.comments = [
      { ...comment('c1', 'Old note', 5), user_name: '', created_by: 'u1' },
      { ...comment('c2', 'Named note', 9), user_name: 'Omar Said', created_by: 'u1' },
    ];
    render(panel());
    expect(within(rowOf('Old note')).getByText('Team member')).toBeTruthy();
    expect(within(rowOf('Old note')).queryByText('u1')).toBeNull();
    expect(within(rowOf('Named note')).getByText('Omar Said')).toBeTruthy();
  });

  it('asks before dropping an edit and hands focus back to Edit', () => {
    state.comments = [comment('c1', 'First note', 5), comment('c2', 'Second note', 9)];
    render(panel());
    fireEvent.click(within(rowOf('First note')).getByRole('button', { name: 'Edit comment' }));
    fireEvent.change(screen.getByRole('textbox', { name: 'Edit the comment' }), {
      target: { value: 'First note, revised' },
    });
    fireEvent.click(screen.getByRole('button', { name: 'Cancel' }));
    const ask = screen.getByRole('alertdialog', { name: 'Discard your edit?' });
    fireEvent.click(within(ask).getByRole('button', { name: 'Keep editing' }));
    expect(
      screen.getByRole<HTMLTextAreaElement>('textbox', { name: 'Edit the comment' }).value,
    ).toBe('First note, revised');
    fireEvent.click(screen.getByRole('button', { name: 'Cancel' }));
    fireEvent.click(
      within(screen.getByRole('alertdialog', { name: 'Discard your edit?' })).getByRole('button', {
        name: 'Discard changes',
      }),
    );
    expect(screen.queryByRole('textbox', { name: 'Edit the comment' })).toBeNull();
    expect(document.activeElement).toBe(
      within(rowOf('First note')).getByRole('button', { name: 'Edit comment' }),
    );
  });

  it('keeps the comments shown when a refresh fails, and says so quietly', () => {
    state.comments = [comment('c1', 'First note', 5)];
    state.error = 'The server is away.';
    render(panel());
    expect(screen.getByText('First note')).toBeTruthy();
    expect(screen.queryByText('The discussion could not load')).toBeNull();
    const notice = screen.getByText('Could not load the latest comments. The server is away.');
    expect(notice.closest('[role="status"]')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Try again' }));
    expect(reloadComments).toHaveBeenCalledTimes(1);
  });

  it('raises the failure when a refresh fails with no comments to show', () => {
    state.comments = [];
    state.error = 'The server is away.';
    render(panel());
    expect(screen.getByRole('alert').textContent).toContain('The discussion could not load');
    expect(screen.queryByText(/Could not load the latest comments/)).toBeNull();
  });

  it('moves focus to the next comment once a deleted one leaves', async () => {
    state.comments = [comment('c1', 'First note', 5), comment('c2', 'Second note', 9)];
    const view = render(panel());
    fireEvent.click(within(rowOf('First note')).getByRole('button', { name: 'Delete comment' }));
    await act(async () => {
      fireEvent.click(
        within(screen.getByRole('alertdialog')).getByRole('button', { name: 'Delete' }),
      );
      await Promise.resolve();
    });
    expect(deleteEntity).toHaveBeenCalledTimes(1);
    state.comments = [comment('c2', 'Second note', 9)];
    view.rerender(panel());
    expect(document.activeElement).toBe(rowOf('Second note'));
  });

  it('announces a pin and keeps focus on it', async () => {
    state.comments = [comment('c1', 'First note', 5)];
    render(panel());
    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: 'Pin comment' }));
      await Promise.resolve();
    });
    expect(announce).toHaveBeenCalledWith('Comment pinned to the top');
    expect(document.activeElement).toBe(screen.getByRole('button', { name: 'Pin comment' }));
  });

  it('finds the unpinned comment again once the reload moves it down', async () => {
    const pinned = { ...comment('c2', 'Older note', 9), is_pinned: true };
    state.comments = [comment('c1', 'Newer note', 5), pinned];
    state.loading = true;
    const view = render(panel());
    await act(async () => {
      fireEvent.click(within(rowOf('Older note')).getByRole('button', { name: 'Unpin comment' }));
      await Promise.resolve();
    });
    expect(announce).toHaveBeenCalledWith('Comment unpinned');

    (document.activeElement as HTMLElement | null)?.blur();
    state.comments = [comment('c1', 'Newer note', 5), comment('c2', 'Older note', 9)];
    state.loading = false;
    state.error = null;
    reloadComments.mockClear();
    view.rerender(panel());
    expect(document.activeElement).toBe(
      within(rowOf('Older note')).getByRole('button', { name: 'Pin comment' }),
    );
  });

  it('leaves focus where the viewer moved it while the reload runs', async () => {
    state.comments = [{ ...comment('c1', 'First note', 5), is_pinned: true }];
    state.loading = true;
    const view = render(panel());
    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: 'Unpin comment' }));
      await Promise.resolve();
    });
    const composer = screen.getByRole('textbox', { name: 'Write a comment' });
    composer.focus();
    state.comments = [comment('c1', 'First note', 5)];
    state.loading = false;
    state.error = null;
    reloadComments.mockClear();
    view.rerender(panel());
    expect(document.activeElement).toBe(composer);
  });

  it('returns focus to the composer after posting', async () => {
    state.comments = [];
    render(panel());
    const composer = screen.getByRole<HTMLTextAreaElement>('textbox', { name: 'Write a comment' });
    fireEvent.change(composer, { target: { value: 'Started on it' } });
    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: 'Post comment' }));
      await Promise.resolve();
    });
    expect(createEntity).toHaveBeenCalledTimes(1);
    expect(composer.value).toBe('');
    expect(document.activeElement).toBe(composer);
    expect(announce).toHaveBeenCalledWith('Comment posted');
  });

  it('keeps what was typed while the comment was on its way', async () => {
    state.comments = [];
    let finish: (value: object) => void = () => undefined;
    createEntity.mockImplementationOnce(() => new Promise<object>((resolve) => (finish = resolve)));
    render(panel());
    const composer = screen.getByRole<HTMLTextAreaElement>('textbox', { name: 'Write a comment' });
    fireEvent.change(composer, { target: { value: 'Started on it' } });
    fireEvent.click(screen.getByRole('button', { name: 'Post comment' }));
    fireEvent.change(composer, { target: { value: 'Started on it Blocked on the supplier' } });
    await act(async () => {
      finish({});
      await Promise.resolve();
    });
    expect(createEntity).toHaveBeenCalledTimes(1);
    expect(composer.value).toBe('Blocked on the supplier');

    fireEvent.change(composer, { target: { value: 'Second note' } });
    createEntity.mockImplementationOnce(() => new Promise<object>((resolve) => (finish = resolve)));
    fireEvent.click(screen.getByRole('button', { name: 'Post comment' }));
    fireEvent.change(composer, { target: { value: 'A different note' } });
    await act(async () => {
      finish({});
      await Promise.resolve();
    });
    expect(composer.value).toBe('A different note');
  });

  it('posts the teammates picked with @ and draws their names apart', async () => {
    state.comments = [
      {
        ...comment('c1', 'Thanks @Omar Said for the count', 5),
        mentions: [{ user_id: 'u2', name: 'Omar Said' }],
      },
    ];
    render(panel());
    const named = screen.getByText('@Omar Said');
    expect(named.dataset['mention']).toBe('u2');
    expect(named.closest('p')?.textContent).toBe('Thanks @Omar Said for the count');

    const composer = screen.getByRole<HTMLTextAreaElement>('textbox', { name: 'Write a comment' });
    expect(screen.getByText('Type @ to mention a teammate.')).toBeTruthy();
    fireEvent.change(composer, { target: { value: 'Can @om' } });
    const options = within(screen.getByRole('listbox', { name: 'People to mention' })).getAllByRole(
      'option',
    );
    expect(options.map((o) => o.textContent)).toEqual(['Omar Saidomar@example.com']);
    fireEvent.click(options[0]!);
    expect(composer.value).toBe('Can @Omar Said ');
    fireEvent.change(composer, { target: { value: 'Can @Omar Said check the shelf?' } });
    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: 'Post comment' }));
      await Promise.resolve();
    });
    expect(createEntity).toHaveBeenCalledWith('Comment', {
      entity_type: 'task',
      entity_id: 't1',
      content: 'Can @Omar Said check the shelf?',
      mentions: [{ user_id: 'u2', name: 'Omar Said' }],
    });
  });

  it('keeps an edited comment’s mentions that are still in its text', async () => {
    state.comments = [
      {
        ...comment('c1', '@Omar Said and @Nadia, count it', 5),
        mentions: [
          { user_id: 'u2', name: 'Omar Said' },
          { user_id: 'u3', name: 'Nadia' },
        ],
        updated_at: '2026-12-01T10:00:00Z',
      },
    ];
    render(panel());
    fireEvent.click(screen.getByRole('button', { name: 'Edit comment' }));
    fireEvent.change(screen.getByRole('textbox', { name: 'Edit the comment' }), {
      target: { value: '@Omar Said, count it' },
    });
    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: 'Save' }));
      await Promise.resolve();
    });
    expect(updateEntity).toHaveBeenCalledWith(
      'Comment',
      'c1',
      { content: '@Omar Said, count it', mentions: [{ user_id: 'u2', name: 'Omar Said' }] },
      '2026-12-01T10:00:00Z',
    );
  });

  it('marks and focuses the comment a link points at', () => {
    state.comments = [comment('c1', 'First note', 5), comment('c2', 'Second note', 9)];
    render(panel('/erp/collaboration/board?task=t1&comment=c2'));
    expect(rowOf('Second note').getAttribute('aria-current')).toBe('true');
    expect(rowOf('First note').getAttribute('aria-current')).toBeNull();
    expect(document.activeElement).toBe(rowOf('Second note'));
  });

  it('offers the @ lookup to anyone who may post, without the right to read people', () => {
    state.denied = 'users:view';
    render(panel());
    expect(screen.getByText('Type @ to mention a teammate.')).toBeTruthy();
    fireEvent.change(screen.getByRole('textbox', { name: 'Write a comment' }), {
      target: { value: 'Hi @om' },
    });
    expect(screen.getByRole('listbox', { name: 'People to mention' })).toBeTruthy();
    expect(lookups.at(-1)).toMatch(/^collaboration:mention-members:/);
  });

  it('leaves out the @ lookup when editing without the right to post', () => {
    state.denied = 'comment:create';
    state.comments = [comment('c1', 'Mine', 5)];
    render(panel());
    expect(screen.queryByRole('textbox', { name: 'Write a comment' })).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: 'Edit comment' }));
    fireEvent.change(screen.getByRole('textbox', { name: 'Edit the comment' }), {
      target: { value: 'Hi @om' },
    });
    expect(screen.queryByRole('listbox')).toBeNull();
    expect(lookups).toEqual([]);
  });

  it('forgets a posted mention, so a later plain @name tells no one', async () => {
    state.comments = [];
    render(panel());
    const composer = screen.getByRole<HTMLTextAreaElement>('textbox', { name: 'Write a comment' });
    fireEvent.change(composer, { target: { value: '@om' } });
    fireEvent.click(screen.getByRole('option', { name: /Omar Said/ }));
    fireEvent.change(composer, { target: { value: '@Omar Said please check' } });
    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: 'Post comment' }));
      await Promise.resolve();
    });
    expect(createEntity).toHaveBeenLastCalledWith('Comment', {
      entity_type: 'task',
      entity_id: 't1',
      content: '@Omar Said please check',
      mentions: [{ user_id: 'u2', name: 'Omar Said' }],
    });

    fireEvent.change(composer, { target: { value: 'Done, thanks @Omar Said' } });
    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: 'Post comment' }));
      await Promise.resolve();
    });
    expect(createEntity).toHaveBeenLastCalledWith('Comment', {
      entity_type: 'task',
      entity_id: 't1',
      content: 'Done, thanks @Omar Said',
      mentions: [],
    });
  });

  it('keeps a mention picked while the comment before it was posting', async () => {
    state.comments = [];
    let finish: (value: object) => void = () => undefined;
    createEntity.mockImplementationOnce(() => new Promise<object>((resolve) => (finish = resolve)));
    render(panel());
    const composer = screen.getByRole<HTMLTextAreaElement>('textbox', { name: 'Write a comment' });
    fireEvent.change(composer, { target: { value: 'Counted' } });
    fireEvent.click(screen.getByRole('button', { name: 'Post comment' }));
    fireEvent.change(composer, { target: { value: 'Counted @om' } });
    fireEvent.click(screen.getByRole('option', { name: /Omar Said/ }));
    await act(async () => {
      finish({});
      await Promise.resolve();
    });
    expect(composer.value).toBe('@Omar Said ');
    fireEvent.change(composer, { target: { value: '@Omar Said recount' } });
    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: 'Post comment' }));
      await Promise.resolve();
    });
    expect(createEntity).toHaveBeenLastCalledWith('Comment', {
      entity_type: 'task',
      entity_id: 't1',
      content: '@Omar Said recount',
      mentions: [{ user_id: 'u2', name: 'Omar Said' }],
    });
  });
});
