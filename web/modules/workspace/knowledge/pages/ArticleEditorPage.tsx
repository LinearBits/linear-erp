import {
  useDeferredValue,
  useEffect,
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
  type KeyboardEvent,
  type MouseEvent,
} from 'react';
import { flushSync } from 'react-dom';
import { useLocation, useNavigate } from 'react-router-dom';
import { HistoryIcon, PenLineIcon, SaveIcon } from 'lucide-react';
import { Btn, Skeleton, useToast } from '@linearbits/sdk/ui';
import type { ErpRecord } from '@erp/kit/entity';
import { createEntity, getEntity, updateEntity } from '@erp-platform/api/client';
import { ErpApiError } from '@erp-platform/api/http';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import { useErpCan } from '@erp/hooks/useErpSession';
import { useQueryParam } from '@erp/hooks/useQueryParam';
import { useViewMode } from '@erp/hooks/useScreenPref';
import { ErpFormError, focusFirstInvalid } from '@erp/components/ErpFormError';
import { ErpPage } from '@erp/components/ErpPage';
import { LoadFailed } from '@erp/components/HubParts';
import { useReviewResource } from '@erp/components/useReviewResource';
import { ConfirmDialog } from '@erp/components/Sheet';
import { useFocusRescue } from '@erp/components/focusRescue';
import { ArchivedRibbon } from '@erp/components/ArchivedRibbon';
import { AttachmentsPanel } from '@erp/components/AttachmentsPanel';
import { usePageKeys } from '@erp/components/pageKeys';
import { RecordAutomationBar } from '@erp/components/RecordAutomationBar';
import { RefreshButton } from '@erp/components/RefreshButton';
import { RecordLoadFailed } from '@erp/components/RecordLoadFailed';
import { countBlanks, nextBlank } from '@erp/components/templates/textTemplate';
import { TextTemplateBar } from '@erp/components/templates/TextTemplateBar';
import { useTemplateFacts } from '@erp/components/templates/useTemplateFacts';
import { ErpColumns, ErpStack, SplitView } from '@erp/components/PageKit';
import { useUnsavedChanges } from '@erp/components/UnsavedChanges';
import { articleBlocks } from '../lib/articleText';
import { ARTICLE_CATEGORIES, ARTICLE_PARTS, ARTICLE_VARIABLES } from '../lib/articleParts';
import { ARTICLE_TEMPLATES } from '../lib/articleTemplates';
import {
  ArticleFields,
  ArticleSearch,
  ArticleStatusBar,
  OutlineNav,
  PreviewPanel,
  WritingPane,
} from '../components/EditorParts';
import { VersionsPanel } from '../components/VersionsPanel';
import { draftChanges, draftOf, EMPTY_DRAFT, newArticle, type Draft } from '../lib/draft';
import {
  applyBlock,
  EDITOR_MODES,
  outline,
  readingMinutes,
  versionPayload,
  wordCount,
  type BlockKind,
  type EditorMode,
} from '../lib/editor';
import { articlesPath, editorPath } from '../lib/paths';
import { recordText as text } from '../lib/record';
import { reviewState } from '../lib/review';
import { useDocumentLock } from '../hooks/useDocumentLock';

const MODE_VALUES: readonly EditorMode[] = EDITOR_MODES.map((m) => m.value);
const MODE_PARAMS: readonly (EditorMode | '')[] = MODE_VALUES;
const HISTORY_PARAMS = ['1'] as const;

/** Router state the editor arrives with right after creating the article. */
interface EditorArrival {
  readonly created?: boolean;
}

function justCreated(state: unknown): boolean {
  return typeof state === 'object' && state !== null && (state as EditorArrival).created === true;
}

/**
 * `/erp/knowledge/write` (new) and `/erp/knowledge/write?id=<id>`: the
 * article editor (linear-erp KnowledgeBase editor) — Markdown with block
 * buttons, a live preview the way readers see it, the outline, and the
 * version history (`?history=1`): each save keeps the text it replaces as a
 * `DocumentVersion`, which can be put back into the editor. The layout is
 * remembered and shareable (`?mode=`); leaving with unsaved text asks first.
 */
export default function ArticleEditorPage() {
  const [id] = useQueryParam('id', '');
  const article = useReviewResource(id ? `entity:Document:record:${id}` : null, (signal) =>
    getEntity('Document', id, signal),
  );

  if (id && !article.data) {
    return (
      <ErpPage size="default" icon={PenLineIcon} eyebrow="Knowledge" title="Article">
        {article.error ? (
          <RecordLoadFailed
            noun="article"
            title="This article could not open"
            record={article}
            back={{ to: articlesPath(), label: 'All articles' }}
          />
        ) : (
          <ErpStack tight>
            <Skeleton className="h-9 w-2/3" ariaLabel="Loading the article" />
            <Skeleton className="h-80" />
          </ErpStack>
        )}
      </ErpPage>
    );
  }
  // A new id starts a fresh editor with that article's text.
  return (
    <ArticleEditor
      key={id || 'new'}
      id={id}
      record={article.data}
      reloading={article.loading}
      readError={article.lastError || article.error}
      updatedAt={article.updatedAt}
      onReload={article.reload}
    />
  );
}

function ArticleEditor({
  id,
  record,
  reloading,
  readError,
  updatedAt,
  onReload,
}: {
  readonly id: string;
  readonly record: ErpRecord | undefined;
  readonly reloading: boolean;
  readonly readError: string | null | undefined;
  readonly updatedAt: number | null | undefined;
  readonly onReload: () => void;
}) {
  usePageKeys({ r: { run: onReload, label: 'Refresh article' } }, Boolean(id));
  const navigate = useNavigate();
  const location = useLocation();
  const toast = useToast();
  const can = useErpCan();
  const [rememberedMode, rememberMode] = useViewMode<EditorMode>(MODE_VALUES, 'split', 'mode');
  const [modeParam, setModeParam] = useQueryParam<EditorMode | ''>('mode', '', {
    allowed: MODE_PARAMS,
  });
  const mode: EditorMode = modeParam || rememberedMode;
  const [historyParam, setHistoryParam] = useQueryParam<'1' | ''>('history', '', {
    allowed: HISTORY_PARAMS,
  });
  const showHistory = historyParam === '1';
  const editorRef = useRef<HTMLTextAreaElement>(null);
  const formRef = useRef<HTMLDivElement>(null);
  const armSaved = useFocusRescue(formRef);
  const [draft, setDraft] = useState<Draft>(() => (record ? draftOf(record) : EMPTY_DRAFT));
  const [summary, setSummary] = useState('');
  const [saving, setSaving] = useState(false);
  const writing = useRef(false);
  const [restoring, setRestoring] = useState(false);
  const [selection, setSelection] = useState<readonly [number, number] | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [titleError, setTitleError] = useState<string | null>(null);
  // What the last save stored, until the re-read of the article replaces `record`.
  const [stored, setStored] = useState<{
    readonly from: ErpRecord;
    readonly record: ErpRecord;
  } | null>(null);
  const current = stored && stored.from === record ? stored.record : record;
  const [base, setBase] = useState(current);
  const saved = useMemo(() => (base ? draftOf(base) : EMPTY_DRAFT), [base]);
  const patch = draftChanges(draft, saved);
  const dirty = Object.keys(patch).length > 0;
  const conflict = Boolean(
    dirty &&
    current &&
    current !== base &&
    Object.keys(draftChanges(draftOf(current), saved)).length,
  );
  const restore = () => {
    setBase(current);
    setDraft(current ? draftOf(current) : EMPTY_DRAFT);
    setError(null);
    setTitleError(null);
    setSummary('');
    setRestoring(false);
  };
  useEffect(() => {
    if (current === base || conflict || saving) return;
    if (!dirty) {
      setBase(current);
      setDraft(current ? draftOf(current) : EMPTY_DRAFT);
      setError(null);
      setTitleError(null);
      setSummary('');
      setRestoring(false);
    } else {
      setBase(current);
    }
  }, [current, base, conflict, saving, dirty]);
  const shown = useDeferredValue(draft.content);
  const blocks = useMemo(() => articleBlocks(shown), [shown]);
  const words = useMemo(() => wordCount(shown), [shown]);
  const minutes = useMemo(() => readingMinutes(shown), [shown]);
  const headings = useMemo(() => outline(draft.content), [draft.content]);
  const mayWrite = id ? can('documents:edit') : can('documents:create');
  const lock = useDocumentLock(id, mayWrite);
  const editable = mayWrite && (id ? lock?.locked === true && !readError : !saving);
  const { guard, prompt } = useUnsavedChanges(dirty && mayWrite, {
    body: 'This article has changes that are not saved. Leaving now drops them.',
  });
  const created = justCreated(location.state);

  // The arrival note is read once: a reload or a return to this entry leaves focus alone.
  useEffect(() => {
    if (!created) return;
    const active = document.activeElement;
    if (active === null || active === document.body) editorRef.current?.focus();
    void navigate(
      { pathname: location.pathname, search: location.search, hash: location.hash },
      { replace: true, state: null },
    );
  }, [created, navigate, location.pathname, location.search, location.hash]);

  const chooseMode = (next: EditorMode) => {
    rememberMode(next);
    setModeParam(next === 'split' ? null : next, { push: true });
  };

  const setHistory = (open: boolean) => setHistoryParam(open ? '1' : null, { push: true });

  const backTo = articlesPath(id || undefined);
  const leave = (event: MouseEvent<HTMLAnchorElement>) => {
    if (!dirty || !mayWrite) return;
    if (event.button !== 0 || event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) {
      return;
    }
    event.preventDefault();
    guard(() => void navigate(backTo));
  };

  const insert = (kind: BlockKind) => {
    const el = editorRef.current;
    const from = el?.selectionStart ?? draft.content.length;
    const to = el?.selectionEnd ?? from;
    const result = applyBlock(draft.content, from, to, kind);
    setDraft((d) => ({ ...d, content: result.text }));
    requestAnimationFrame(() => {
      el?.focus();
      el?.setSelectionRange(result.cursor, result.cursor);
    });
  };

  const jumpTo = (at: number, end = at) => {
    if (mode === 'preview') {
      setSelection([at, end]);
      chooseMode('write');
      return;
    }
    const el = editorRef.current;
    if (!el) return;
    el.focus();
    el.setSelectionRange(at, end);
  };
  useLayoutEffect(() => {
    if (!selection || !editorRef.current) return;
    editorRef.current.focus();
    editorRef.current.setSelectionRange(...selection);
    setSelection(null);
  }, [mode, selection]);

  const { facts } = useTemplateFacts();
  const blanks = useMemo(() => countBlanks(shown), [shown]);
  const goToBlank = () => {
    const el = editorRef.current;
    const spot = el && nextBlank(draft.content, el.selectionEnd);
    if (!spot) return;
    el.focus();
    // Selected, so that typing replaces the blank.
    el.setSelectionRange(spot[0], spot[1]);
  };

  const save = async () => {
    if (saving || writing.current || !editable || conflict || (id && !dirty)) return;
    if (!draft.title.trim()) {
      flushSync(() => setTitleError('Give the article a title.'));
      focusFirstInvalid(formRef.current);
      return;
    }
    writing.current = true;
    setSaving(true);
    setError(null);
    setTitleError(null);
    try {
      if (!id) {
        const made = await createEntity('Document', newArticle(draft));
        invalidateErpResources('entity:Document:');
        toast.push('Draft saved. Submit it for review when it is ready.', 'success');
        const newId = typeof made.id === 'string' ? made.id : '';
        const arrival: EditorArrival = { created: true };
        if (newId) void navigate(editorPath(newId), { replace: true, state: arrival });
        return;
      }
      if (!record || !current) return;
      const sent = draft;
      const textChanged = draft.title !== saved.title || draft.content !== saved.content;
      const updated = await updateEntity(
        'Document',
        id,
        patch,
        text(current, 'updated_at') || undefined,
      );
      // The replaced text is kept once the save went through: a refused save
      // (someone saved in between) replaced nothing.
      let kept = true;
      if (textChanged) {
        try {
          await createEntity(
            'DocumentVersion',
            versionPayload({ id, title: saved.title, content: saved.content }, summary, ''),
          );
        } catch {
          kept = false;
        }
      }
      const next = { ...current, ...updated };
      armSaved(editorRef);
      setStored({ from: record, record: next });
      setBase(next);
      setDraft((d) => (d === sent ? draftOf(next) : d));
      invalidateErpResources('entity:Document:');
      invalidateErpResources('entity:DocumentVersion:');
      setSummary((value) => (value === summary ? '' : value));
      const reviewedAgain =
        text(current, 'approval_status') === 'approved' &&
        text(next, 'approval_status') === 'pending_review';
      if (!kept) {
        toast.push('Saved, but the earlier version could not be kept.', 'error');
      } else if (reviewedAgain) {
        toast.push(
          'Saved. The article stays published while its new text waits for a review.',
          'success',
        );
      } else if (textChanged) {
        toast.push('Saved. The earlier text is in the version history.', 'success');
      } else {
        toast.push('Article settings saved.', 'success');
      }
    } catch (err) {
      setError(
        err instanceof ErpApiError && err.status === 412
          ? 'Someone saved this article since you opened it. Copy your text, reload, and apply it again.'
          : err instanceof Error && err.message
            ? err.message
            : 'Could not save the article.',
      );
    } finally {
      writing.current = false;
      setSaving(false);
    }
  };

  const onKeyDown = (event: KeyboardEvent<HTMLElement>) => {
    if ((event.metaKey || event.ctrlKey) && event.key.toLowerCase() === 's') {
      event.preventDefault();
      void save();
    }
  };

  const review = reviewState(text(current, 'approval_status'));

  const workspace = (
    <ErpStack className="min-w-0">
      <ArticleFields
        fieldsRef={formRef}
        draft={draft}
        readOnly={!editable}
        titleError={titleError}
        onChange={(change) => {
          setDraft((d) => ({ ...d, ...change }));
          if (change.title !== undefined) setTitleError(null);
        }}
      />

      {editable && (
        <div className="flex flex-wrap items-center gap-x-4 gap-y-1.5">
          <TextTemplateBar
            surface="knowledge-article"
            label="Start from a structure"
            builtIn={ARTICLE_TEMPLATES}
            parts={ARTICLE_PARTS}
            categories={ARTICLE_CATEGORIES}
            variables={ARTICLE_VARIABLES}
            facts={facts}
            current={{ title: draft.title, category: draft.category, content: draft.content }}
            useLabel="Use this structure"
            quick={4}
            openBlanks
            onUse={(next) => {
              setDraft((d) => ({
                ...d,
                title: next['title'] ?? '',
                category: next['category'] ?? '',
                content: next['content'] ?? '',
              }));
              setTitleError(null);
            }}
          />
          {blanks > 0 && mode !== 'preview' && (
            <Btn size="xs" variant="quiet" onClick={goToBlank}>
              {`Next blank (${blanks} left)`}
            </Btn>
          )}
        </div>
      )}

      <ArticleSearch content={draft.content} onSelect={jumpTo} />
      <ErpColumns
        from={showHistory && id ? 'xl' : 'lg'}
        template={mode === 'split' ? undefined : 'minmax(0, 1fr)'}
        align="stretch"
        className="min-w-0 gap-[var(--erp-gap,0.5rem)]"
      >
        {mode !== 'preview' && (
          <WritingPane
            editorRef={editorRef}
            content={draft.content}
            readOnly={!editable}
            askSummary={
              !!id && editable && (patch['title'] !== undefined || patch['content'] !== undefined)
            }
            summary={summary}
            onInsert={insert}
            onContentChange={(content) => setDraft((d) => ({ ...d, content }))}
            onSummaryChange={setSummary}
          />
        )}
        {mode !== 'write' && (
          <PreviewPanel title={draft.title} blocks={blocks} resetKeys={[blocks]} />
        )}
      </ErpColumns>

      {headings.length > 1 && <OutlineNav headings={headings} onJump={jumpTo} />}
    </ErpStack>
  );

  return (
    <ErpPage
      size="default"
      icon={PenLineIcon}
      eyebrow="Knowledge"
      title={id ? draft.title || 'Untitled article' : 'New article'}
      description="Write in Markdown or with the block buttons; the preview shows it the way readers will. Each save keeps the text it replaces."
      actions={
        <>
          {id && <RefreshButton loading={reloading} onClick={onReload} updatedAt={updatedAt} />}
          {id && (
            <Btn
              variant={showHistory ? 'primary' : 'ghost'}
              icon={<HistoryIcon className="size-3.5" />}
              aria-pressed={showHistory}
              onClick={() => setHistory(!showHistory)}
            >
              History
            </Btn>
          )}
          {mayWrite && dirty && (
            <Btn variant="quiet" disabled={saving} onClick={() => setRestoring(true)}>
              {id ? 'Restore saved article' : 'Clear draft'}
            </Btn>
          )}
          {mayWrite && (
            <Btn
              variant="primary"
              icon={<SaveIcon className="size-3.5" />}
              loading={saving}
              disabled={!editable || conflict || (!!id && !dirty)}
              aria-keyshortcuts="Meta+S Control+S"
              onClick={() => void save()}
            >
              {id ? 'Save' : 'Save draft'}
            </Btn>
          )}
        </>
      }
    >
      <ErpStack onKeyDown={onKeyDown}>
        <ArchivedRibbon record={record} statusField="approval_status" />
        {id && (
          <RecordAutomationBar
            entity="Document"
            recordId={id}
            recordLabel={saved.title}
            record={current}
          />
        )}
        <ArticleStatusBar
          backTo={backTo}
          backLabel={id ? 'Review and publishing' : 'All articles'}
          onLeave={leave}
          review={review}
          dirty={dirty}
          lock={lock}
          words={words}
          minutes={minutes}
          mode={mode}
          onModeChange={chooseMode}
        />
        {error && <ErpFormError>{error}</ErpFormError>}
        {readError && (
          <LoadFailed
            title="Could not refresh the article"
            error={readError}
            onRetry={onReload}
            quiet
          />
        )}
        {conflict && (
          <ErpFormError>
            The saved article changed. Copy your edits before restoring the latest version.
          </ErpFormError>
        )}

        {id ? (
          <SplitView
            inspectorTitle="Version history"
            open={showHistory}
            onOpenChange={setHistory}
            width="18rem"
            inspector={
              <VersionsPanel
                documentId={id}
                current={draft.content}
                unsaved={dirty}
                readOnly={!editable || conflict || saving}
                onRestore={(title, content) => {
                  setDraft((d) => ({ ...d, title: title || d.title, content }));
                  setSummary('Put back an earlier version');
                  toast.push('The earlier version is in the editor. Save to keep it.', 'success');
                }}
              />
            }
          >
            {workspace}
          </SplitView>
        ) : (
          workspace
        )}
        {id && <AttachmentsPanel entity="Document" recordId={id} />}
      </ErpStack>
      {prompt}
      <ConfirmDialog
        open={restoring}
        title={id ? 'Restore the saved article?' : 'Clear this draft?'}
        body="Your unsaved text and article settings will be replaced."
        confirmLabel={id ? 'Restore saved article' : 'Clear draft'}
        onConfirm={restore}
        onClose={() => setRestoring(false)}
      />
    </ErpPage>
  );
}
