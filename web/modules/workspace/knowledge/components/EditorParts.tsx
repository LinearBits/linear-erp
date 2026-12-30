import { useMemo, useState, type MouseEvent, type Ref } from 'react';
import { Link } from 'react-router-dom';
import {
  ArrowLeftIcon,
  CheckSquareIcon,
  CodeIcon,
  Heading2Icon,
  Heading3Icon,
  ListIcon,
  ListOrderedIcon,
  LockIcon,
  MinusIcon,
  QuoteIcon,
  type LucideIcon,
} from 'lucide-react';
import {
  Chip,
  Btn,
  chromeText,
  cn,
  Field,
  focusRing,
  RADIUS_CTRL,
  TextArea,
  TextInput,
} from '@linearbits/sdk/ui';
import type { ErpFieldOption } from '@erp/kit/entity';
import { countOf } from '@erp/kit/format';
import { StatusChip } from '@erp/components/CommerceBlocks';
import { SearchField } from '@erp/components/HubParts';
import { ErpPanel } from '@erp/components/ErpPage';
import { ErpSwitch, ErpToolbar } from '@erp/components/PageKit';
import { Segments } from '@erp/components/Segments';
import { ArticleBody } from './ArticleBody';
import type { ArticleBlock } from '../lib/articleText';
import type { Draft } from '../lib/draft';
import {
  BLOCK_KINDS,
  EDITOR_MODES,
  type BlockKind,
  type EditorMode,
  type OutlineEntry,
} from '../lib/editor';
import type { DocumentLock } from '../hooks/useDocumentLock';

const BLOCK_ICONS: Readonly<Record<BlockKind, LucideIcon>> = {
  h2: Heading2Icon,
  h3: Heading3Icon,
  bullet: ListIcon,
  number: ListOrderedIcon,
  check: CheckSquareIcon,
  quote: QuoteIcon,
  code: CodeIcon,
  divider: MinusIcon,
};

/** Buttons that turn the selected lines into a heading, list, quote, code, or divider. */
function BlockToolbar({ onInsert }: { readonly onInsert: (kind: BlockKind) => void }) {
  return (
    <div role="toolbar" aria-label="Insert a block" className="flex flex-wrap gap-0.5">
      {BLOCK_KINDS.map((kind) => {
        const Icon = BLOCK_ICONS[kind.value];
        return (
          <button
            tabIndex={0}
            key={kind.value}
            type="button"
            title={kind.label}
            aria-label={kind.label}
            onClick={() => onInsert(kind.value)}
            className={cn(
              focusRing,
              RADIUS_CTRL,
              'grid size-7 place-items-center text-ink3 hover:bg-[var(--eh-soft)] hover:text-[var(--eh-ink)]',
            )}
          >
            <Icon aria-hidden="true" className="size-3.5" />
          </button>
        );
      })}
    </div>
  );
}

/** The article's headings; each moves the cursor to its line. */
export function OutlineNav({
  headings,
  onJump,
}: {
  readonly headings: readonly OutlineEntry[];
  readonly onJump: (at: number) => void;
}) {
  return (
    <nav aria-label="Outline" className="flex flex-wrap items-baseline gap-x-3 gap-y-1">
      <span className={cn(chromeText.xs, 'font-semibold text-ink3')}>Outline</span>
      {headings.map((h) => (
        <button
          tabIndex={0}
          key={`${h.at}-${h.text}`}
          type="button"
          onClick={() => onJump(h.at)}
          className={cn(
            chromeText.xs,
            focusRing,
            'text-[var(--eh-ink)] hover:underline',
            h.level === 3 && 'text-ink2',
          )}
        >
          {h.text}
        </button>
      ))}
    </nav>
  );
}

export function ArticleSearch({
  content,
  onSelect,
}: {
  readonly content: string;
  readonly onSelect: (from: number, to: number) => void;
}) {
  const [query, setQuery] = useState('');
  const [index, setIndex] = useState(-1);
  const matches = useMemo(() => {
    if (!query) return [];
    const pattern = new RegExp(query.replace(/[.*+?^{}()|[\]\\]/g, '\\$&'), 'giu');
    return Array.from(content.matchAll(pattern), (match) => match.index);
  }, [content, query]);
  const select = (step: number) => {
    const next =
      index < 0
        ? step > 0
          ? 0
          : matches.length - 1
        : (index + step + matches.length) % matches.length;
    const start = matches[next];
    if (start === undefined) return;
    setIndex(next);
    onSelect(start, start + query.length);
  };
  return (
    <div className="flex flex-wrap items-center gap-2">
      <SearchField
        label="Find in article"
        placeholder="Find in article"
        className="w-52 max-w-full"
        value={query}
        onChange={(value) => {
          setQuery(value);
          setIndex(-1);
        }}
        onClear={() => {
          setQuery('');
          setIndex(-1);
        }}
      />
      {query && (
        <>
          <span role="status" className={cn(chromeText.xs, 'text-ink2')}>
            {matches.length === 0
              ? 'No matches'
              : index >= 0 && index < matches.length
                ? `${index + 1} of ${matches.length}`
                : countOf(matches.length, 'match', 'matches')}
          </span>
          <Btn size="xs" variant="quiet" disabled={!matches.length} onClick={() => select(-1)}>
            Previous match
          </Btn>
          <Btn size="xs" variant="quiet" disabled={!matches.length} onClick={() => select(1)}>
            Next match
          </Btn>
        </>
      )}
    </div>
  );
}

/** The article's title, category, and who may read it. */
export function ArticleFields({
  draft,
  readOnly,
  titleError,
  fieldsRef,
  onChange,
}: {
  readonly draft: Draft;
  readonly readOnly: boolean;
  /** Why the title cannot be saved as it is. */
  readonly titleError: string | null;
  readonly fieldsRef: Ref<HTMLDivElement>;
  readonly onChange: (patch: Partial<Draft>) => void;
}) {
  return (
    <div
      ref={fieldsRef}
      className="grid gap-[var(--erp-gap,0.5rem)] sm:grid-cols-[minmax(0,2fr)_minmax(0,1fr)_auto] sm:items-end"
    >
      <Field label="Title" dense required={!readOnly} error={titleError ?? undefined}>
        <TextInput
          value={draft.title}
          maxLength={200}
          readOnly={readOnly}
          autoComplete="off"
          placeholder="How to close the till"
          onChange={(e) => onChange({ title: e.target.value })}
        />
      </Field>
      <Field label="Category" dense>
        <TextInput
          value={draft.category}
          maxLength={80}
          readOnly={readOnly}
          autoComplete="off"
          placeholder="Store operations"
          onChange={(e) => onChange({ category: e.target.value })}
        />
      </Field>
      <ErpSwitch
        label="Every member can read it"
        checked={draft.isPublic}
        disabled={readOnly}
        onChange={(isPublic) => onChange({ isPublic })}
        className="sm:pb-1.5"
      />
    </div>
  );
}

/** The draft the way readers will see it; a failed render retries when `resetKeys` change. */
export function PreviewPanel({
  title,
  blocks,
  resetKeys,
}: {
  readonly title: string;
  readonly blocks: readonly ArticleBlock[];
  readonly resetKeys: readonly unknown[];
}) {
  return (
    <ErpPanel title="Preview" className="min-w-0" resetKeys={resetKeys}>
      <div className="max-h-[36rem] overflow-y-auto p-[var(--erp-panel-pad,0.75rem)]">
        <h2 className={cn(chromeText.title, 'mb-3 break-words text-ink')}>
          {title || 'Untitled article'}
        </h2>
        {blocks.length > 0 ? (
          <ArticleBody blocks={blocks} />
        ) : (
          <p className={cn(chromeText.sm, 'text-ink3')}>Nothing written yet.</p>
        )}
      </div>
    </ErpPanel>
  );
}

/** The article's Markdown with the block buttons, and what changed when a save keeps the earlier text. */
export function WritingPane({
  editorRef,
  content,
  readOnly,
  askSummary,
  summary,
  onInsert,
  onContentChange,
  onSummaryChange,
}: {
  readonly editorRef: Ref<HTMLTextAreaElement>;
  readonly content: string;
  readonly readOnly: boolean;
  /** Whether a save keeps the earlier text as a version, so it asks what changed. */
  readonly askSummary: boolean;
  readonly summary: string;
  readonly onInsert: (kind: BlockKind) => void;
  readonly onContentChange: (content: string) => void;
  readonly onSummaryChange: (summary: string) => void;
}) {
  return (
    <div className="flex min-w-0 flex-col gap-1.5">
      {!readOnly && <BlockToolbar onInsert={onInsert} />}
      <TextArea
        ref={editorRef}
        aria-label="Article text"
        value={content}
        readOnly={readOnly}
        rows={22}
        spellCheck
        placeholder={'# A heading\n\nWrite the steps, one per line:\n- First\n- Then'}
        className="min-h-[28rem] resize-y font-mono leading-relaxed"
        onChange={(e) => onContentChange(e.target.value)}
      />
      {askSummary && (
        <Field label="What changed (kept with the earlier version)" dense>
          <TextInput
            value={summary}
            maxLength={200}
            placeholder="Added the refund steps"
            onChange={(e) => onSummaryChange(e.target.value)}
          />
        </Field>
      )}
    </div>
  );
}

/** The way back, where the article stands, its length, and the editor layout. */
export function ArticleStatusBar({
  backTo,
  backLabel,
  onLeave,
  review,
  dirty,
  lock,
  words,
  minutes,
  mode,
  onModeChange,
}: {
  readonly backTo: string;
  readonly backLabel: string;
  readonly onLeave: (event: MouseEvent<HTMLAnchorElement>) => void;
  readonly review: ErpFieldOption | null;
  readonly dirty: boolean;
  readonly lock: DocumentLock | null;
  readonly words: number;
  readonly minutes: number;
  readonly mode: EditorMode;
  readonly onModeChange: (mode: EditorMode) => void;
}) {
  return (
    <ErpToolbar
      label="Article status"
      start={
        <>
          <Link
            to={backTo}
            onClick={onLeave}
            className={cn(
              chromeText.xs,
              focusRing,
              'inline-flex items-center gap-1 text-[var(--eh-ink)] hover:underline',
            )}
          >
            <ArrowLeftIcon aria-hidden="true" className="size-3 rtl:-scale-x-100" />
            {backLabel}
          </Link>
          {review && <StatusChip option={review} />}
          {dirty && (
            <Chip tone="warn" icon={null}>
              Unsaved changes
            </Chip>
          )}
          {lock && (
            <Chip tone={lock.locked ? 'good' : 'warn'} icon={<LockIcon className="size-3" />}>
              {lock.locked ? 'Edit lock active' : (lock.conflict ?? 'Edit lock not held')}
            </Chip>
          )}
        </>
      }
      end={
        <>
          <span className={cn(chromeText.xs, 'text-ink3 tabular-nums')}>
            {`${countOf(words, 'word')} · ${minutes} min read · ⌘/Ctrl + S saves`}
          </span>
          <Segments
            label="Editor layout"
            options={EDITOR_MODES}
            value={mode}
            onChange={onModeChange}
          />
        </>
      }
    />
  );
}
