import type { FormEvent } from 'react';
import { PencilIcon, PinIcon, Trash2Icon } from 'lucide-react';
import { Btn, Chip, chromeText, cn, focusRing } from '@linearbits/sdk/ui';
import type { ErpRecord } from '@erp/kit/entity';
import { Timestamp } from '@erp/components/Timestamp';
import { readMentions, splitMentions, type Mention } from '../lib/mentions';
import { text } from '../lib/records';
import { MentionTextArea } from './MentionTextArea';

/**
 * One comment in a record's discussion: author, when, edited and pinned
 * marks, the pin/edit/delete controls, and either its text (the people it
 * mentions drawn apart) or an edit form.
 */
export function CommentRow({
  row,
  currentErpUserId,
  mayEdit,
  mayDelete,
  editing,
  busy,
  editDraft,
  onEditDraftChange,
  editMentions,
  onEditMentionsChange,
  mayMention,
  linked = false,
  onTogglePin,
  onStartEdit,
  onCancelEdit,
  onSaveEdit,
  onDelete,
}: {
  readonly row: ErpRecord;
  readonly currentErpUserId: string;
  readonly mayEdit: boolean;
  readonly mayDelete: boolean;
  readonly editing: boolean;
  /** A pin, edit or delete of this comment is in flight. */
  readonly busy: boolean;
  readonly editDraft: string;
  readonly onEditDraftChange: (value: string) => void;
  readonly editMentions: readonly Mention[];
  readonly onEditMentionsChange: (mentions: Mention[]) => void;
  /** `@` looks people up in the edit form. */
  readonly mayMention: boolean;
  /** The comment a link (`?comment=`) points at: marked until another is opened. */
  readonly linked?: boolean | undefined;
  readonly onTogglePin: (row: ErpRecord) => Promise<void>;
  readonly onStartEdit: (row: ErpRecord) => void;
  readonly onCancelEdit: (id: string) => void;
  readonly onSaveEdit: (e: FormEvent, row: ErpRecord) => Promise<void>;
  readonly onDelete: (row: ErpRecord) => void;
}) {
  const id = String(row.id);
  const authorId = text(row, 'created_by_id');
  const createdBy = text(row, 'created_by');
  // The server stamps `created_by` with the author's id when no name was saved.
  const author =
    text(row, 'user_name') || (createdBy !== authorId ? createdBy : '') || 'Team member';
  const isAuthor = Boolean(currentErpUserId) && currentErpUserId === authorId;
  const pinned = row['is_pinned'] === true;
  const edited = row['is_edited'] === true;
  return (
    <li
      data-comment={id}
      tabIndex={-1}
      aria-current={linked || undefined}
      className={cn(
        focusRing,
        'flex flex-col gap-1.5 py-2.5',
        linked && '-mx-2 rounded-sm bg-accent/5 px-2',
      )}
    >
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="flex min-w-0 flex-wrap items-center gap-1.5">
          <span className={cn(chromeText.xs, 'font-semibold text-ink')}>{author}</span>
          <Timestamp
            value={row['created_at']}
            show="relative"
            className={cn(chromeText.xs, 'text-ink3')}
          />
          {edited && <span className={cn(chromeText.xs, 'text-ink3')}>(edited)</span>}
          {pinned && (
            <Chip tone="accent" icon={<PinIcon className="size-2.5" />}>
              Pinned
            </Chip>
          )}
        </div>
        <div className="flex items-center gap-1" data-print="hide">
          {mayEdit && (
            <Btn
              size="xs"
              variant="ghost"
              data-control="pin"
              disabled={busy}
              onClick={() => void onTogglePin(row)}
              aria-label={pinned ? 'Unpin comment' : 'Pin comment'}
              title={pinned ? 'Unpin comment' : 'Pin comment'}
            >
              <PinIcon className="size-3" />
            </Btn>
          )}
          {mayEdit && isAuthor && !editing && (
            <Btn
              size="xs"
              variant="ghost"
              data-control="edit"
              disabled={busy}
              onClick={() => onStartEdit(row)}
              aria-label="Edit comment"
              title="Edit comment"
            >
              <PencilIcon className="size-3" />
            </Btn>
          )}
          {mayDelete && isAuthor && (
            <Btn
              size="xs"
              variant="ghost"
              disabled={busy}
              onClick={() => onDelete(row)}
              aria-label="Delete comment"
              title="Delete comment"
            >
              <Trash2Icon className="size-3" />
            </Btn>
          )}
        </div>
      </div>
      {editing ? (
        <form
          onSubmit={(e) => void onSaveEdit(e, row)}
          className="flex flex-col gap-2"
          data-print="hide"
        >
          <MentionTextArea
            rows={2}
            aria-label="Edit the comment"
            value={editDraft}
            onValueChange={onEditDraftChange}
            mentions={editMentions}
            onMentionsChange={onEditMentionsChange}
            enabled={mayMention}
            excludeUserId={currentErpUserId}
          />
          <div className="flex justify-end gap-1.5">
            <Btn type="button" size="xs" variant="ghost" onClick={() => onCancelEdit(id)}>
              Cancel
            </Btn>
            <Btn
              type="submit"
              size="xs"
              variant="primary"
              loading={busy}
              disabled={!editDraft.trim()}
            >
              Save
            </Btn>
          </div>
        </form>
      ) : (
        <p className={cn(chromeText.sm, 'whitespace-pre-wrap text-ink2')}>
          {splitMentions(text(row, 'content'), readMentions(row['mentions'])).map((part, index) =>
            part.mention ? (
              <span
                key={index}
                data-mention={part.mention.user_id}
                className="rounded-sm bg-accent/10 px-0.5 font-medium text-accent"
              >
                {part.text}
              </span>
            ) : (
              part.text
            ),
          )}
        </p>
      )}
    </li>
  );
}
