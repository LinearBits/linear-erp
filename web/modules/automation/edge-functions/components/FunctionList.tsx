import { useEffect, useMemo, type ReactNode, type RefObject } from 'react';
import { BracesIcon, Code2Icon } from 'lucide-react';
import { Chip, chromeText, cn, EmptyStatePresentational, Skeleton } from '@linearbits/sdk/ui';
import { LoadFailed as RefreshFailed } from '@erp/components/CommerceBlocks';
import { LoadFailed, NoMatches, SearchField } from '@erp/components/HubParts';
import { NewButton } from '@erp/components/NewButton';
import { ErpSection, ErpToolbar } from '@erp/components/PageKit';
import { useListCursor } from '@erp/components/pageKeys';
import { Segments, type SegmentOption } from '@erp/components/Segments';
import { useQueryText } from '@erp/hooks/useQueryParam';
import { useScreenPref } from '@erp/hooks/useScreenPref';
import { countOf, showingOf } from '@erp/kit/format';
import {
  countByStatus,
  filterFunctions,
  STATUS_FILTERS,
  type EdgeFunction,
  type StatusFilter,
} from '../lib/functions';

const ROW_PAD = 'px-[var(--erp-cell-x,0.75rem)] py-[var(--erp-cell-y,0.5rem)]';

export function FunctionList({
  functions,
  total,
  loading,
  error,
  onRetry,
  selectedId,
  onSelect,
  onCreate,
  listRef,
}: {
  readonly functions: readonly EdgeFunction[];
  /** Every function in the workspace; more than `functions` when the read was capped. */
  readonly total: number;
  readonly loading: boolean;
  readonly error: string | null;
  readonly onRetry: () => void;
  readonly selectedId: string;
  readonly onSelect: (fn: EdgeFunction) => void;
  /** Starts a new function from the empty state; omitted for read-only viewers. */
  readonly onCreate?: (() => void) | undefined;
  /** The rows' list, so the page can move focus to a neighbour after a delete. */
  readonly listRef: RefObject<HTMLUListElement | null>;
}) {
  const [query, setQuery] = useQueryText('q');
  const [status, setStatus] = useScreenPref<StatusFilter>('status', 'all', {
    allowed: STATUS_FILTERS,
  });
  const counts = useMemo(() => countByStatus(functions), [functions]);
  const visible = useMemo(
    () => filterFunctions(functions, query, status),
    [functions, query, status],
  );
  const { activeKey, setActiveKey, rowProps } = useListCursor(visible, (fn) => fn.id, {
    onOpen: onSelect,
  });
  useEffect(() => {
    if (activeKey) listRef.current?.querySelector<HTMLElement>('[data-active="true"]')?.focus();
  }, [activeKey, listRef]);
  const statusOptions: readonly SegmentOption<StatusFilter>[] = [
    { value: 'all', label: 'All', count: counts.all },
    { value: 'active', label: 'Active', count: counts.active, tone: 'good' },
    { value: 'off', label: 'Off', count: counts.off, tone: 'neutral' },
  ];
  const clearFilters = () => {
    setQuery('');
    setStatus('all');
  };
  const capped = total > functions.length;
  const searched = query.trim();

  let body: ReactNode;
  if (functions.length === 0 && loading) {
    body = (
      <ul aria-busy="true" aria-label="Loading functions" className="divide-y divide-edge">
        {['a', 'b', 'c'].map((key) => (
          <li key={key} className={ROW_PAD}>
            <Skeleton className="h-4 w-3/4" />
          </li>
        ))}
      </ul>
    );
  } else if (functions.length === 0 && error) {
    body = (
      <LoadFailed
        title="Could not load functions"
        error={error}
        onRetry={onRetry}
        className="m-[var(--erp-panel-pad,0.75rem)]"
      />
    );
  } else if (functions.length === 0) {
    body = (
      <div className="p-[var(--erp-panel-pad,0.75rem)]">
        <EmptyStatePresentational
          compact
          icon={Code2Icon}
          title={onCreate ? 'Write your first function' : 'No edge functions yet'}
          description={
            onCreate
              ? 'Write a handler in the editor, or start from one of the starters.'
              : 'Functions created in this workspace appear here.'
          }
        >
          {onCreate && <NewButton noun="function" shortcut={false} onClick={onCreate} />}
        </EmptyStatePresentational>
      </div>
    );
  } else if (visible.length === 0) {
    body = (
      <NoMatches
        title={searched ? `No functions match “${searched}”` : 'No functions match'}
        hint={
          capped
            ? `Search covers only the first ${countOf(functions.length, 'function')} by name. Try another word, or show every status.`
            : 'Try another name or description, or show every status.'
        }
        onClear={clearFilters}
        bare
      />
    );
  } else {
    body = (
      <ul
        ref={listRef}
        aria-label="Functions"
        className="max-h-[min(36rem,65dvh)] divide-y divide-edge overflow-y-auto"
      >
        {visible.map((fn) => {
          const selected = fn.id === selectedId;
          return (
            <li key={fn.id}>
              <button
                type="button"
                data-fn-id={fn.id}
                tabIndex={0}
                {...rowProps(fn.id)}
                aria-current={selected || undefined}
                onClick={() => onSelect(fn)}
                onFocus={() => setActiveKey(fn.id)}
                className={cn(
                  ROW_PAD,
                  'erp-cursor-row flex w-full items-center justify-between gap-2 text-start text-sm outline-none hover:bg-panel2 focus-visible:ring-2 focus-visible:ring-accent/70 focus-visible:ring-inset',
                  selected && 'bg-[var(--eh-soft)]',
                )}
              >
                <span className="min-w-0">
                  <span className="block truncate font-mono text-ink">{fn.name || fn.id}</span>
                  {fn.description && (
                    <span className={cn(chromeText.xs, 'block truncate text-ink3')}>
                      {fn.description}
                    </span>
                  )}
                </span>
                <Chip tone={fn.active ? 'good' : 'muted'} icon={null}>
                  {fn.active ? 'Active' : 'Off'}
                </Chip>
              </button>
            </li>
          );
        })}
      </ul>
    );
  }

  return (
    <ErpSection id="functions" title="Functions" icon={BracesIcon} count={total} landmark>
      {functions.length > 0 && error && (
        <RefreshFailed
          quiet
          what="the latest functions"
          error={error}
          onRetry={onRetry}
          className="m-[var(--erp-panel-pad,0.75rem)]"
        />
      )}
      {functions.length > 0 && (
        <ErpToolbar
          label="Find functions"
          className="border-b border-edge p-[var(--erp-panel-pad,0.75rem)]"
          start={
            <>
              <SearchField
                label="Search functions"
                placeholder="Search name or description"
                value={query}
                onChange={setQuery}
                onClear={() => setQuery('')}
                className="w-full"
                slashFocus
              />
              <Segments<StatusFilter>
                label="Show functions"
                options={statusOptions}
                value={status}
                onChange={setStatus}
              />
            </>
          }
        />
      )}
      {body}
      {capped && (
        <p
          className={cn(chromeText.xs, ROW_PAD, 'm-0 border-t border-edge text-ink3 tabular-nums')}
        >
          {showingOf(functions.length, total, 'function')}
        </p>
      )}
    </ErpSection>
  );
}
