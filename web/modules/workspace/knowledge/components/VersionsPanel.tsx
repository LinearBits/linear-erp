import { useDeferredValue, useMemo, useState } from 'react';
import { HistoryIcon, RotateCcwIcon } from 'lucide-react';
import {
  Btn,
  chromeText,
  cn,
  EmptyState,
  focusRing,
  RADIUS_CTRL,
  Skeleton,
} from '@linearbits/sdk/ui';
import { countOf, formatCount, formatDate } from '@erp/kit/format';
import { listEntities } from '@erp-platform/api/client';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { LoadFailed as LoadFailedLine } from '@erp/components/CommerceBlocks';
import { CopyButton } from '@erp/components/CopyButton';
import { matchTerms } from '@erp/kit/termSearch';
import { LoadFailed, SearchField } from '@erp/components/HubParts';
import { ConfirmDialog } from '@erp/components/Sheet';
import { Timestamp } from '@erp/components/Timestamp';
import { ArticleBody } from './ArticleBody';
import { articleBlocks } from '../lib/articleText';
import { recordText as text } from '../lib/record';
import { lineDiff, versionText } from '../lib/editor';

const VERSION_FIELDS = [
  'id',
  'version_number',
  'title',
  'content',
  'change_summary',
  'created_by_name',
  'created_at',
];

/** The text each save replaced, newest first, with what changed since and a way to put it back. */
export function VersionsPanel({
  documentId,
  current,
  unsaved,
  onRestore,
  readOnly = false,
}: {
  readonly documentId: string;
  readonly current: string;
  /** The editor holds changes that putting a version back would replace. */
  readonly unsaved: boolean;
  readonly onRestore: (title: string, content: string) => void;
  readonly readOnly?: boolean;
}) {
  const versions = useErpResource(`entity:DocumentVersion:knowledge:${documentId}`, (signal) =>
    listEntities('DocumentVersion', {
      size: 50,
      sort: '-created_at',
      filter: { document_id: documentId },
      fields: VERSION_FIELDS,
      signal,
    }),
  );
  const [open, setOpen] = useState<string | null>(null);
  const [confirming, setConfirming] = useState(false);
  const rows = versions.data?.items ?? [];
  const [query, setQuery] = useState('');
  const [oldest, setOldest] = useState(false);
  const matches = matchTerms(query);
  const visible = rows.filter((v) =>
    matches(
      text(v, 'title'),
      text(v, 'change_summary'),
      text(v, 'created_by_name'),
      String(v['version_number'] ?? ''),
    ),
  );
  if (oldest) visible.reverse();
  const chosen = visible.find((v) => v.id === open);
  const chosenText = chosen ? versionText(chosen['content']) : '';
  const chosenBlocks = useMemo(() => articleBlocks(chosenText), [chosenText]);
  const compared = useDeferredValue(current);
  const diff = useMemo(
    () => (chosen ? lineDiff(chosenText, compared) : null),
    [chosen, chosenText, compared],
  );
  const canRestore = !readOnly && !versions.loading && !versions.error && !versions.lastError;
  const restore = () => {
    if (chosen && canRestore) onRestore(text(chosen, 'title'), chosenText);
    setConfirming(false);
  };

  return (
    <div className="flex flex-col gap-2 p-2">
      {versions.error && versions.data && (
        <LoadFailedLine
          quiet
          what="the versions"
          error={versions.error}
          onRetry={versions.reload}
        />
      )}
      {versions.error && !versions.data ? (
        <LoadFailed
          title="Could not load the versions."
          error={versions.error}
          onRetry={versions.reload}
          bare
        />
      ) : versions.loading && !versions.data ? (
        <Skeleton className="h-16" ariaLabel="Loading versions" />
      ) : versions.data && rows.length === 0 ? (
        <EmptyState
          icon={<HistoryIcon />}
          title="No earlier versions yet"
          hint="Each save keeps the text it replaces here."
        />
      ) : rows.length > 0 ? (
        <>
          <p className={cn(chromeText.xs, 'px-1 text-ink3')}>
            {countOf(rows.length, 'earlier version')}
          </p>
          <SearchField
            label="Search loaded versions"
            value={query}
            onChange={setQuery}
            placeholder="Version, author or summary"
          />
          <Btn variant="quiet" aria-pressed={oldest} onClick={() => setOldest(!oldest)}>
            Oldest first
          </Btn>
          {!visible.length && <p role="status">No matching versions</p>}
          <ol className="flex max-h-72 flex-col gap-0.5 overflow-y-auto" aria-label="Versions">
            {visible.map((v) => {
              const id = String(v.id);
              const active = id === open;
              const author = text(v, 'created_by_name');
              const dated = formatDate(v['created_at']) !== '';
              return (
                <li key={id}>
                  <button
                    tabIndex={0}
                    type="button"
                    aria-pressed={active}
                    onClick={() => setOpen(active ? null : id)}
                    className={cn(
                      focusRing,
                      RADIUS_CTRL,
                      'flex w-full flex-col px-2 py-1 text-start hover:bg-[var(--eh-soft)]',
                      active && 'bg-[var(--eh-soft)]',
                    )}
                  >
                    <span className={cn(chromeText.sm, 'flex items-baseline gap-2 text-ink')}>
                      <span className="font-semibold tabular-nums">{`v${v['version_number'] ?? '?'}`}</span>
                      <span className="truncate text-ink2">
                        {text(v, 'change_summary') || 'Saved'}
                      </span>
                    </span>
                    <span className={cn(chromeText.xs, 'truncate text-ink3')}>
                      <Timestamp value={v['created_at']} show="relative" />
                      {dated && author && ' · '}
                      {author}
                    </span>
                  </button>
                </li>
              );
            })}
          </ol>
        </>
      ) : null}
      {chosen && diff && (
        <div className="flex flex-col gap-2 border-t border-edge pt-2">
          <p className={cn(chromeText.xs, 'text-ink3')}>
            {`Since this version: ${countOf(diff.added, 'line')} added, ${formatCount(diff.removed)} removed.`}
          </p>
          <div className="max-h-56 overflow-y-auto rounded-[var(--radius)] border border-edge bg-panel2 p-2">
            <p className={cn(chromeText.sm, 'mb-1 font-semibold text-ink')}>
              {text(chosen, 'title') || 'Untitled'}
            </p>
            <ArticleBody blocks={chosenBlocks} />
            <CopyButton label="Copy version text" value={chosenText} />
          </div>
          {canRestore && (
            <Btn
              variant="ghost"
              icon={<RotateCcwIcon className="size-3.5" />}
              onClick={() => (unsaved ? setConfirming(true) : restore())}
            >
              Put this version in the editor
            </Btn>
          )}
        </div>
      )}
      <ConfirmDialog
        open={confirming && canRestore && Boolean(chosen)}
        title="Replace your unsaved text?"
        body="The editor has changes that are not saved yet. Putting this version back replaces them."
        confirmLabel="Replace the text"
        onConfirm={restore}
        onClose={() => setConfirming(false)}
      />
    </div>
  );
}
