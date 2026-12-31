import { useEffect, useId, useMemo, useRef, useState, type FormEvent } from 'react';
import { MessageSquareIcon, SendIcon } from 'lucide-react';
import { announce, Btn, chromeText, cn, EmptyState, useToast } from '@linearbits/sdk/ui';
import type { ErpRecord } from '@erp/kit/entity';
import { createEntity, deleteEntity, listEntities, updateEntity } from '@erp-platform/api/client';
import { invalidateErpResources, useErpResource } from '@erp-platform/api/useErpResource';
import { useErpCan } from '@erp/hooks/useErpSession';
import { useErpCurrentWorkspace } from '@erp/hooks/useErpWorkspaces';
import { useQueryParam } from '@erp/hooks/useQueryParam';
import { LoadFailed as RefreshFailed } from '@erp/components/CommerceBlocks';
import { ErpFormError } from '@erp/components/ErpFormError';
import { matchTerms } from '@erp/kit/termSearch';
import { LoadFailed, SearchField } from '@erp/components/HubParts';
import { ErpSection } from '@erp/components/PageKit';
import { PanelBoundary } from '@erp/components/PanelBoundary';
import { ConfirmDialog } from '@erp/components/Sheet';
import { useUnsavedChanges } from '@erp/components/UnsavedChanges';
import { commentsResourceKey, orderComments } from '../lib/comments';
import { mentionsIn, readMentions, type Mention } from '../lib/mentions';
import { errorText, nextFocusId, text } from '../lib/records';
import { CommentRow } from './CommentRow';
import { ListSkeleton } from './ListSkeleton';
import { MentionTextArea } from './MentionTextArea';

type FocusTarget =
  | {
      readonly kind: 'control';
      readonly id: string;
      readonly control: 'pin' | 'edit';
      readonly placed?: boolean;
    }
  | { readonly kind: 'after-delete'; readonly removed: string; readonly next: string | null };

/**
 * A record's discussion: post, pin, edit and delete comments, pinned first.
 * Typing `@` mentions a teammate, who is notified. A link to one comment
 * (`?comment=<id>`) scrolls to it and marks it.
 * Embedded it is bare (for a sheet); otherwise it is a foldable section.
 * `onDirtyChange` tells the host while a comment or an edit is unsaved, so it
 * can ask before closing the sheet or panel that holds it.
 */
export function RecordCommentsPanel({
  entityType,
  entityId,
  title = 'Discussion',
  embedded = false,
  flush = false,
  level,
  onDirtyChange,
}: {
  readonly entityType: 'project' | 'task';
  readonly entityId: string;
  readonly title?: string;
  readonly embedded?: boolean;
  readonly flush?: boolean;
  readonly level?: 2 | 3 | undefined;
  readonly onDirtyChange?: ((dirty: boolean) => void) | undefined;
}) {
  const toast = useToast();
  const can = useErpCan();
  const workspace = useErpCurrentWorkspace();
  const currentErpUserId = workspace?.erpUserId ?? '';

  const mayView = can('comment:view');
  const mayCreate = can('comment:create');
  const mayEdit = can('comment:edit');
  const mayDelete = can('comment:delete');
  // The @ list reads the company's members with the right to post (comment:create), not users:view.
  const mayMention = mayCreate;
  const [linkedComment] = useQueryParam('comment', '');

  const key = mayView && entityId ? commentsResourceKey(entityType, entityId) : null;
  const comments = useErpResource(key, (signal) =>
    listEntities('Comment', {
      filter: { entity_type: entityType, entity_id: entityId },
      sort: '-created_at',
      size: 100,
      signal,
    }),
  );

  const [draft, setDraft] = useState('');
  const [draftMentions, setDraftMentions] = useState<Mention[]>([]);
  // What the composer holds now, read when a post lands: typing goes on while it posts.
  const latestDraft = useRef('');
  const changeDraft = (value: string) => {
    latestDraft.current = value;
    setDraft(value);
  };
  const [submitting, setSubmitting] = useState(false);
  const [editingId, setEditingId] = useState<string | null>(null);
  const [editDraft, setEditDraft] = useState('');
  const [editMentions, setEditMentions] = useState<Mention[]>([]);
  const [busyId, setBusyId] = useState<string | null>(null);
  const [formError, setFormError] = useState<string | null>(null);
  const [pendingDelete, setPendingDelete] = useState<ErpRecord | null>(null);

  const ordered = useMemo(() => orderComments(comments.data?.items ?? []), [comments.data]);
  const [query, setQuery] = useState('');
  const [scope, setScope] = useState('');
  const matches = matchTerms(query);
  const visible = ordered.filter(
    (row) =>
      String(row.id) === editingId ||
      ((scope !== 'pinned' || row['is_pinned'] === true) &&
        (scope !== 'mine' || (!!currentErpUserId && row['created_by_id'] === currentErpUserId)) &&
        matches(text(row, 'content'), text(row, 'user_name'))),
  );
  const errorId = useId();
  const listRef = useRef<HTMLUListElement>(null);
  const composerRef = useRef<HTMLTextAreaElement>(null);
  const pendingFocus = useRef<FocusTarget | null>(null);
  const shownLinked = useRef('');
  const submittingNewRef = useRef(false);
  const mutatingIdsRef = useRef(new Set<string>());

  const editingRow =
    editingId === null ? undefined : ordered.find((r) => String(r.id) === editingId);
  const draftDirty = draft.trim() !== '';
  const editDirty =
    editingId !== null && editDraft.trim() !== (editingRow ? text(editingRow, 'content') : '');
  const dirty = draftDirty || editDirty;
  useUnsavedChanges(draftDirty);
  const { guard: guardEdit, prompt: editPrompt } = useUnsavedChanges(editDirty, {
    title: 'Discard your edit?',
    body: 'Your changes to this comment have not been saved.',
    cancelLabel: 'Keep editing',
  });

  useEffect(() => {
    if (!onDirtyChange) return undefined;
    onDirtyChange(dirty);
    return () => onDirtyChange(false);
  }, [dirty, onDirtyChange]);

  useEffect(() => {
    const want = pendingFocus.current;
    if (!want || busyId !== null) return;
    const rowOf = (id: string) =>
      Array.from(listRef.current?.querySelectorAll<HTMLElement>('[data-comment]') ?? []).find(
        (el) => el.dataset['comment'] === id,
      ) ?? null;
    if (want.kind === 'control') {
      const row = rowOf(want.id);
      if (!row) {
        if (!comments.loading) pendingFocus.current = null;
        return;
      }
      const active = document.activeElement;
      if (!want.placed || active === null || active === document.body) {
        const button = row.querySelector<HTMLButtonElement>(
          `button[data-control="${want.control}"]`,
        );
        (button ?? row).focus();
      }
      pendingFocus.current = comments.loading ? { ...want, placed: true } : null;
      return;
    }
    if (ordered.some((r) => String(r.id) === want.removed)) {
      if (comments.error) pendingFocus.current = null;
      return;
    }
    pendingFocus.current = null;
    ((want.next === null ? null : rowOf(want.next)) ?? composerRef.current)?.focus();
  });

  useEffect(() => {
    if (!linkedComment || shownLinked.current === linkedComment) return;
    const row = Array.from(
      listRef.current?.querySelectorAll<HTMLElement>('[data-comment]') ?? [],
    ).find((el) => el.dataset['comment'] === linkedComment);
    if (!row) return;
    shownLinked.current = linkedComment;
    row.scrollIntoView?.({ block: 'center' });
    row.focus({ preventScroll: true });
  }, [linkedComment, ordered]);

  const closeEdit = (id: string) => {
    setEditingId(null);
    setEditDraft('');
    pendingFocus.current = { kind: 'control', id, control: 'edit' };
  };

  const startEdit = (row: ErpRecord) =>
    guardEdit(() => {
      setEditingId(String(row.id));
      setEditDraft(text(row, 'content'));
      setEditMentions(readMentions(row['mentions']));
    });

  const cancelEdit = (id: string) => guardEdit(() => closeEdit(id));

  const reloadComments = () => {
    invalidateErpResources(commentsResourceKey(entityType, entityId));
    comments.reload();
  };

  const submitNew = async (e: FormEvent) => {
    e.preventDefault();
    const sent = draft;
    const content = sent.trim();
    if (!content || !entityId || submitting || submittingNewRef.current) return;
    submittingNewRef.current = true;
    setSubmitting(true);
    setFormError(null);
    try {
      await createEntity('Comment', {
        entity_type: entityType,
        entity_id: entityId,
        content,
        mentions: mentionsIn(content, draftMentions),
      });
      // The composer stays editable while posting: keep what was typed after the post,
      // and only the mentions picked in it, so a later plain "@Name" tells no one.
      const now = latestDraft.current;
      const remaining = now.startsWith(sent) ? now.slice(sent.length).trimStart() : now;
      changeDraft(remaining);
      setDraftMentions((picked) => mentionsIn(remaining, picked));
      reloadComments();
      composerRef.current?.focus();
      announce('Comment posted');
    } catch (err) {
      setFormError(errorText(err, 'Could not post comment.'));
    } finally {
      submittingNewRef.current = false;
      setSubmitting(false);
    }
  };

  const togglePin = async (row: ErpRecord) => {
    const id = String(row.id);
    if (mutatingIdsRef.current.has(id)) return;
    mutatingIdsRef.current.add(id);
    const pin = row['is_pinned'] !== true;
    setBusyId(id);
    try {
      await updateEntity('Comment', id, { is_pinned: pin });
      pendingFocus.current = { kind: 'control', id, control: 'pin' };
      announce(pin ? 'Comment pinned to the top' : 'Comment unpinned');
      reloadComments();
    } catch (err) {
      toast.push(errorText(err, 'Could not update pin.'), 'error');
    } finally {
      mutatingIdsRef.current.delete(id);
      setBusyId(null);
    }
  };

  const saveEdit = async (e: FormEvent, row: ErpRecord) => {
    e.preventDefault();
    const id = String(row.id);
    const content = editDraft.trim();
    if (!content || mutatingIdsRef.current.has(id)) return;
    mutatingIdsRef.current.add(id);
    setBusyId(id);
    try {
      await updateEntity(
        'Comment',
        id,
        { content, mentions: mentionsIn(content, editMentions) },
        typeof row.updated_at === 'string' ? row.updated_at : undefined,
      );
      closeEdit(id);
      reloadComments();
    } catch (err) {
      toast.push(errorText(err, 'Could not edit comment.'), 'error');
    } finally {
      mutatingIdsRef.current.delete(id);
      setBusyId(null);
    }
  };

  const removeComment = async (row: ErpRecord) => {
    const id = String(row.id);
    if (mutatingIdsRef.current.has(id)) return;
    mutatingIdsRef.current.add(id);
    setBusyId(id);
    try {
      await deleteEntity('Comment', id);
      pendingFocus.current = {
        kind: 'after-delete',
        removed: id,
        next: nextFocusId(
          visible.map((r) => String(r.id)),
          [id],
        ),
      };
      toast.push('Comment removed', 'success');
      reloadComments();
    } catch (err) {
      toast.push(errorText(err, 'Could not delete comment.'), 'error');
    } finally {
      mutatingIdsRef.current.delete(id);
      setBusyId(null);
      setPendingDelete(null);
    }
  };

  if (!mayView) return null;

  const content = (
    <div className="flex flex-col gap-3">
      {formError && <ErpFormError id={errorId}>{formError}</ErpFormError>}
      {comments.error &&
        (ordered.length > 0 ? (
          <RefreshFailed
            quiet
            what="the latest comments"
            error={comments.error}
            onRetry={comments.reload}
          />
        ) : (
          <LoadFailed
            title="The discussion could not load"
            error={comments.error}
            onRetry={comments.reload}
            bare
          />
        ))}
      {mayCreate && (
        <form onSubmit={(e) => void submitNew(e)} className="flex flex-col gap-2" data-print="hide">
          <MentionTextArea
            ref={composerRef}
            rows={2}
            aria-label="Write a comment"
            aria-describedby={formError ? errorId : undefined}
            placeholder={
              entityType === 'project'
                ? 'Post a project update or question…'
                : 'Add a note or status update for this task…'
            }
            value={draft}
            onValueChange={changeDraft}
            mentions={draftMentions}
            onMentionsChange={setDraftMentions}
            enabled={mayMention}
            excludeUserId={currentErpUserId}
          />
          <div className="flex items-center justify-end gap-2">
            {mayMention && (
              <p className={cn(chromeText.xs, 'me-auto text-ink3')}>
                Type @ to mention a teammate.
              </p>
            )}
            <Btn
              type="submit"
              size="xs"
              variant="primary"
              loading={submitting}
              disabled={!draft.trim()}
              icon={<SendIcon className="size-3" />}
            >
              Post comment
            </Btn>
          </div>
        </form>
      )}

      {ordered.length > 0 && (
        <div className="flex flex-wrap items-center gap-2">
          <SearchField
            label="Search loaded comments"
            value={query}
            onChange={setQuery}
            placeholder="Comment or author"
          />
          <select
            aria-label="Discussion filter"
            value={scope}
            onChange={(e) => setScope(e.target.value)}
          >
            <option value="">All comments</option>
            <option value="pinned">Pinned comments</option>
            {currentErpUserId && <option value="mine">My comments</option>}
          </select>
        </div>
      )}
      {!comments.data ? (
        comments.loading && <ListSkeleton label="Loading discussion" rows={2} rowClassName="h-12" />
      ) : ordered.length === 0 ? (
        !comments.error && (
          <EmptyState
            className="py-5"
            icon={<MessageSquareIcon />}
            title="No comments yet"
            {...(mayCreate ? { hint: 'Leave the first update above.' } : {})}
          />
        )
      ) : visible.length === 0 ? (
        <p role="status">No matching comments in this discussion page</p>
      ) : (
        <ul ref={listRef} className="divide-y divide-edge">
          {visible.map((row) => {
            const id = String(row.id);
            return (
              <CommentRow
                key={id}
                row={row}
                currentErpUserId={currentErpUserId}
                mayEdit={mayEdit}
                mayDelete={mayDelete}
                editing={editingId === id}
                busy={busyId === id}
                editDraft={editDraft}
                onEditDraftChange={setEditDraft}
                editMentions={editMentions}
                onEditMentionsChange={setEditMentions}
                mayMention={mayMention}
                linked={linkedComment === id}
                onTogglePin={togglePin}
                onStartEdit={startEdit}
                onCancelEdit={cancelEdit}
                onSaveEdit={saveEdit}
                onDelete={setPendingDelete}
              />
            );
          })}
        </ul>
      )}
      <ConfirmDialog
        open={pendingDelete !== null}
        title="Delete this comment?"
        body="It is removed from the discussion for everyone. This cannot be undone."
        confirmLabel="Delete"
        busy={pendingDelete !== null && busyId === String(pendingDelete.id)}
        onConfirm={() => {
          if (pendingDelete) void removeComment(pendingDelete);
        }}
        onClose={() => setPendingDelete(null)}
      />
      {editPrompt}
    </div>
  );

  if (embedded) {
    return (
      <PanelBoundary what="the discussion" resetKeys={[entityType, entityId]} bare>
        {content}
      </PanelBoundary>
    );
  }

  return (
    <ErpSection
      id={`${entityType}-discussion`}
      title={title}
      icon={MessageSquareIcon}
      {...(ordered.length > 0 ? { count: ordered.length } : {})}
      padded
      level={level}
      flush={flush}
      resetKeys={[entityType, entityId]}
    >
      {content}
    </ErpSection>
  );
}
