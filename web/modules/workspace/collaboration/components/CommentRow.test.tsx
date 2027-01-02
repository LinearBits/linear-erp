// @vitest-environment happy-dom
import { cleanup, render, screen } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { CommentRow } from './CommentRow';

vi.mock('./MentionTextArea', () => ({
  MentionTextArea: () => null,
}));

afterEach(cleanup);

const baseProps = {
  mayEdit: true,
  mayDelete: true,
  editing: false,
  busy: false,
  editDraft: '',
  onEditDraftChange: vi.fn(),
  editMentions: [],
  onEditMentionsChange: vi.fn(),
  mayMention: false,
  onTogglePin: vi.fn(async () => undefined),
  onStartEdit: vi.fn(),
  onCancelEdit: vi.fn(),
  onSaveEdit: vi.fn(async () => undefined),
  onDelete: vi.fn(),
};

describe('CommentRow author gating', () => {
  it('hides edit and delete buttons when currentErpUserId is empty even if row created_by_id is blank', () => {
    render(
      <ul>
        <CommentRow
          {...baseProps}
          currentErpUserId=""
          row={{
            id: 'c1',
            content: 'Cannot edit anonymously',
            created_by_id: '',
            created_by: '',
            user_name: 'Omar',
            created_at: '2026-10-01T00:00:00Z',
          }}
        />
      </ul>,
    );
    expect(screen.queryByRole('button', { name: 'Edit comment' })).toBeNull();
    expect(screen.queryByRole('button', { name: 'Delete comment' })).toBeNull();
    expect(screen.getByRole('button', { name: 'Pin comment' })).toBeTruthy();
  });

  it('shows edit and delete buttons only when currentErpUserId matches created_by_id', () => {
    render(
      <ul>
        <CommentRow
          {...baseProps}
          currentErpUserId="u1"
          row={{
            id: 'c2',
            content: 'My own comment',
            created_by_id: 'u1',
            created_by: 'Amira',
            created_at: '2026-10-01T00:00:00Z',
          }}
        />
      </ul>,
    );
    expect(screen.getByRole('button', { name: 'Edit comment' })).toBeTruthy();
    expect(screen.getByRole('button', { name: 'Delete comment' })).toBeTruthy();
  });
});
