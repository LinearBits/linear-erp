import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { Navigate, useNavigate, useParams } from 'react-router-dom';
import { ClipboardCheckIcon, EyeOffIcon, ListChecksIcon } from 'lucide-react';
import { chromeText, cn, EmptyState, Skeleton, useToast } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { labelFields, pickRecordLabel } from '@erp/kit/entity';
import { countOf } from '@erp/kit/format';
import { callErpFunction, fetchEntitiesById } from '@erp-platform/api/client';
import { ErpApiError } from '@erp-platform/api/http';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { useErpViewer } from '@erp/hooks/useErpActionContext';
import { useQueryParam } from '@erp/hooks/useQueryParam';
import { useScreenPref } from '@erp/hooks/useScreenPref';
import { ButtonLink } from '@erp/components/ButtonLink';
import { LoadFailed as InlineLoadFailed } from '@erp/components/CommerceBlocks';
import { ErpPage } from '@erp/components/ErpPage';
import { LoadFailed } from '@erp/components/HubParts';
import { ErpEmpty, ErpStack, ErpSwitch } from '@erp/components/PageKit';
import { RecordAutomationBar } from '@erp/components/RecordAutomationBar';
import { RefreshButton } from '@erp/components/RefreshButton';
import { ConfirmDialog } from '@erp/components/Sheet';
import { Timestamp } from '@erp/components/Timestamp';
import { useUnsavedChanges } from '@erp/components/UnsavedChanges';
import { TextLink } from '../components/links';
import { useCountScan, type ScanNote } from '../hooks/useCountScan';
import { useCountSheet, type LineEntry } from '../hooks/useCountSheet';
import { useLineFocus } from '../hooks/useLineFocus';
import { useLineInfo } from '../hooks/useLineInfo';
import {
  addedTogether,
  shownEntries,
  shownPacks,
  unsavedCount,
  type SheetLine,
} from '../lib/countSession';
import { packCountEntry } from '../lib/countPacks';
import {
  codeIndex,
  fillBlankCounts,
  filterCountLines,
  lineKey,
  parseCounted,
  summarizeCount,
  type CountView,
} from '../lib/countSheet';
import type { LineInfo } from '../lib/countSheetLoad';
import { refreshStock } from '../lib/fields';
import { AddFoundItemSheet } from './AddFoundItemSheet';
import type { LineActions } from './CountLineRow';
import { COUNT_TYPE_LABEL } from './CountReviewParts';
import { BlankLinesSheet, FinishCountPanel, SavedNote, type BlankLines } from './CountSheetForm';
import { CountProgress, CountSheetTable, CountSheetToolbar, SHOWN_STEP } from './CountSheetParts';
import { CountUnitsSheet } from './CountUnitsSheet';

const LOADING_INFO: LineInfo = {
  name: 'Loading…',
  variant: '',
  sku: '',
  bin: '',
  codes: [],
  unit: '',
  packs: [],
};
const VIEWS: readonly CountView[] = ['', 'uncounted', 'differences'];

const byShelf = new Intl.Collator(undefined, { numeric: true, sensitivity: 'base' });

/** The order of a walk along the shelves: by bin, the ones without a bin last, then by name. */
function shelfOrder(info: ReadonlyMap<string, LineInfo>) {
  return (a: SheetLine, b: SheetLine) => {
    const x = info.get(a.key);
    const y = info.get(b.key);
    if (Boolean(x?.bin) !== Boolean(y?.bin)) return x?.bin ? -1 : 1;
    return (
      byShelf.compare(x?.bin ?? '', y?.bin ?? '') ||
      byShelf.compare(x?.name ?? '', y?.name ?? '') ||
      byShelf.compare(x?.variant ?? '', y?.variant ?? '')
    );
  };
}

/**
 * `/erp/inventory/count/:id`: a stock count while it is counted. Every count
 * typed or scanned is saved on the server as it is made, so several people can
 * work on one sheet and go on later or on another device. Finishing works out
 * the differences and leaves the count to be approved.
 */
export default function CountSheetPage() {
  const { id = '' } = useParams<{ id: string }>();
  const toast = useToast();
  const navigate = useNavigate();
  const viewer = useErpViewer();
  const sheet = useCountSheet(id);
  const { header, lines, drafts, people, change, discard, add, send } = sheet;
  const info = useLineInfo(header?.warehouse_id ?? '', lines);

  const [blindPref, setBlind] = useScreenPref<boolean>('blind', false);
  const [rawView, setView] = useQueryParam<CountView>('view', '', { allowed: VIEWS });
  const [query, setQuery] = useState('');
  const [scan, setScan] = useState('');
  const [scanNote, setScanNote] = useState<ScanNote | null>(null);
  const [flash, setFlash] = useState<string | null>(null);
  const [shown, setShown] = useState(SHOWN_STEP);
  const [typedNotes, setTypedNotes] = useState<string | null>(null);
  const [confirmFill, setConfirmFill] = useState(false);
  const [adding, setAdding] = useState(false);
  const [naming, setNaming] = useState<string | null>(null);
  const [askBlank, setAskBlank] = useState(false);
  const [finishing, setFinishing] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const opened = useRef(false);

  const closed = header !== null && header.status !== 'in_progress';
  // The company's blind counts keep the books from who cannot approve counts.
  const blindSheet = header?.blind === true;
  const blind = blindPref || blindSheet;
  // A blind sheet has no differences view: it would give the book quantities away.
  const view: CountView = rawView === 'differences' && blind ? '' : rawView;
  const notes = typedNotes ?? header?.notes ?? '';

  const all = useMemo(() => [...lines.values()].sort(shelfOrder(info.info)), [lines, info.info]);
  const entries = useMemo(() => shownEntries(lines, drafts), [lines, drafts]);
  const packCounts = useMemo(() => shownPacks(lines, drafts), [lines, drafts]);
  const byCode = useMemo(() => codeIndex(info.info), [info.info]);
  const summary = useMemo(() => summarizeCount(all, entries), [all, entries]);
  const infoOf = useCallback(
    (line: SheetLine): LineInfo => info.info.get(line.key) ?? LOADING_INFO,
    [info.info],
  );
  const visible = useMemo(
    () =>
      filterCountLines(all, entries, view, query, (line) => {
        const item = info.info.get(line.key) ?? LOADING_INFO;
        return `${item.name} ${item.variant} ${item.sku} ${item.bin}`;
      }) as SheetLine[],
    [all, entries, view, query, info.info],
  );
  const { unsaved, stuck } = unsavedCount(drafts);
  const { register, scrollTo, focusLine, moveFrom, onKeyDown } = useLineFocus(visible);
  const { guard, prompt } = useUnsavedChanges(unsaved > 0 || typedNotes !== null, {
    title: 'Leave the count?',
    body:
      unsaved > 0
        ? `${countOf(unsaved, 'line')} you counted ${unsaved === 1 ? 'is' : 'are'} not saved yet.`
        : 'The notes you wrote are saved when the count is finished.',
  });
  const countsPath = erpModulePath('inventory', 'counts');
  const reviewPath = erpModulePath('inventory', `counts/${id}`);

  const warehouseId = header?.warehouse_id ?? '';
  const warehouse = useErpResource(
    warehouseId ? `entity:Warehouse:labels:${warehouseId}` : null,
    async (signal) => {
      const rows = await fetchEntitiesById(
        'Warehouse',
        [warehouseId],
        signal,
        labelFields('Warehouse'),
      );
      return new Map(rows.map((r) => [String(r.id), pickRecordLabel(r)]));
    },
  );

  useEffect(() => {
    if (!flash) return;
    const timer = window.setTimeout(() => setFlash(null), 1200);
    return () => window.clearTimeout(timer);
  }, [flash]);

  const show = (key: string) => {
    setFlash(key);
    if (!visible.some((line) => line.key === key)) {
      setQuery('');
      setView(null);
    }
    window.requestAnimationFrame(() => scrollTo(key));
  };

  const latest = {
    lines,
    drafts,
    entries,
    packCounts,
    byCode,
    info: info.info,
    register,
    onKeyDown,
    moveFrom,
  };
  const current = useRef(latest);
  current.current = latest;

  // One set of handlers for every row, so typing on a line redraws that line only.
  const lineActions = useMemo<LineActions>(() => {
    const again = (key: string, entry: LineEntry) => change(new Map([[key, entry]]));
    return {
      onEntry: (key, raw) => again(key, { raw }),
      onPacks: (key, packs) => again(key, { raw: packCountEntry(packs), packs }),
      onSame: (key) => {
        const line = current.current.lines.get(key);
        if (!line) return;
        // What the books held when they were read, so that is when it was counted.
        const at = line.stored?.at || line.readAt;
        again(key, { raw: String(line.expected), at });
        current.current.moveFrom(key, 1);
      },
      onUnits: (key) => setNaming(key),
      onKeepTheirs: (key) => discard(key),
      onUseMine: (key) => {
        const { lines: now, drafts: mine } = current.current;
        const draft = mine.get(key);
        if (draft) again(key, { ...draft, seen: now.get(key)?.stored?.at ?? '' });
      },
      onAddBoth: (key) => {
        const { lines: now, drafts: mine } = current.current;
        const line = now.get(key);
        const draft = mine.get(key);
        const both = line && draft ? addedTogether(line, draft) : null;
        if (both) again(key, both);
      },
      onRemove: (key) => {
        if (current.current.lines.get(key)?.stored) again(key, { raw: '' });
        else discard(key);
      },
      onKeyDown: (event, key) => current.current.onKeyDown(event, key),
      registerInput: (key, el) => current.current.register(key, el),
    };
  }, [change, discard]);

  const { addItem, onScan } = useCountScan({
    countId: id,
    now: current,
    change,
    add,
    onNote: setScanNote,
    onUnits: setNaming,
    onShow: show,
  });

  const fillBlanks = () => {
    const countable = all.filter((line) => !line.tracked);
    const filled = fillBlankCounts(countable, entries);
    change(
      new Map(
        countable
          .filter((line) => filled.entries[line.key] !== entries[line.key])
          .map((line) => [line.key, { raw: filled.entries[line.key] ?? '', at: line.readAt }]),
      ),
    );
    const left =
      filled.left +
      all.filter((line) => line.tracked && parseCounted(entries[line.key]) === undefined).length;
    setScanNote(
      left > 0
        ? {
            text: `${countOf(left, 'line')} stayed blank: count ${left === 1 ? 'it' : 'them'} on the shelf. Items kept by serial number or batch, and items the books hold below zero, cannot be filled in.`,
            bad: false,
          }
        : null,
    );
    setConfirmFill(false);
  };

  const finish = async (blankLines?: BlankLines) => {
    setError(null);
    if (stuck > 0) {
      const line = all.find((l) => {
        const draft = drafts.get(l.key);
        return draft && (draft.state !== 'waiting' || parseCounted(draft.raw) === null);
      });
      setError(
        `${countOf(stuck, 'line')} ${stuck === 1 ? 'is' : 'are'} not saved. Settle ${stuck === 1 ? 'it' : 'them'} first.`,
      );
      if (line) {
        setQuery('');
        setView(null);
        window.requestAnimationFrame(() => focusLine(line.key));
      }
      return;
    }
    const blank = summary.lines - summary.counted;
    if (blank > 0 && header?.count_type === 'full_count' && !blankLines) {
      setAskBlank(true);
      return;
    }
    setFinishing(true);
    try {
      if (!(await send())) {
        setError('Some counts did not reach the server yet, so the count was not finished.');
        return;
      }
      const result = await callErpFunction<{
        readonly status?: string;
        readonly approval_note?: string;
      }>('completeStockCount', {
        stock_count_id: id,
        ...(blankLines ? { blank_lines: blankLines } : {}),
        ...(notes.trim() ? { notes: notes.trim() } : {}),
      });
      setTypedNotes(null);
      sheet.finished();
      if (result?.approval_note)
        toast.push(`Count finished and sent for approval. ${result.approval_note}`, 'info');
      else if (result?.status === 'approved') {
        refreshStock();
        toast.push('Count finished. The differences are posted.', 'success');
      } else toast.push('Count finished. Approve it to post the differences.', 'success');
      void navigate(reviewPath);
    } catch (err) {
      setError(err instanceof Error && err.message ? err.message : 'The count was not finished.');
    } finally {
      setFinishing(false);
      setAskBlank(false);
    }
  };

  if (sheet.loadError instanceof ErpApiError && sheet.loadError.status === 404) {
    return (
      <ErpPage size="default" icon={ClipboardCheckIcon} eyebrow="Inventory" title="Count not found">
        <EmptyState
          title="This count was not found"
          hint="It may belong to another company."
          action={
            <TextLink to={countsPath} size="sm">
              All stock counts
            </TextLink>
          }
        />
      </ErpPage>
    );
  }
  if (header && !closed) opened.current = true;
  // A count that was finished before this page was opened is looked at on its review.
  if (closed && !opened.current) return <Navigate to={reviewPath} replace />;

  const named = naming ? lines.get(naming) : undefined;
  const part = [
    header?.part.category_name,
    header?.part.bin_prefix && `bins starting with ${header.part.bin_prefix}`,
  ].filter(Boolean);

  return (
    <ErpPage
      size="default"
      icon={ClipboardCheckIcon}
      eyebrow="Inventory · Stock count"
      title={header ? `Count ${header.count_number}` : 'Stock count'}
      description={
        header
          ? [warehouse.data?.get(warehouseId), COUNT_TYPE_LABEL[header.count_type], ...part]
              .filter(Boolean)
              .join(' · ')
          : undefined
      }
      actions={
        <>
          <ButtonLink
            to={countsPath}
            icon={<ListChecksIcon className="size-3.5" />}
            onClick={(event) => {
              if (
                (unsaved === 0 && typedNotes === null) ||
                event.button !== 0 ||
                event.metaKey ||
                event.ctrlKey ||
                event.shiftKey
              )
                return;
              event.preventDefault();
              guard(() => void navigate(countsPath));
            }}
          >
            Stock counts
          </ButtonLink>
          {header && (
            <RecordAutomationBar
              entity="StockCount"
              recordId={id}
              recordLabel={header.count_number}
            />
          )}
          <RefreshButton loading={!header && !sheet.loadError} onClick={sheet.reload} />
        </>
      }
    >
      <ErpStack>
        {sheet.loadError && !header ? (
          <LoadFailed
            title="Could not load the count"
            error={sheet.loadError.message}
            onRetry={sheet.reload}
          />
        ) : !header ? (
          <Skeleton className="h-64" ariaLabel="Loading the count sheet" />
        ) : (
          <>
            {sheet.loadError && (
              <InlineLoadFailed
                quiet
                what="the latest counts"
                error={sheet.loadError.message}
                onRetry={sheet.reload}
                retryLabel="Retry"
              />
            )}
            {closed && (
              <p role="alert" className={cn(chromeText.sm, 'text-warn')}>
                {header.status === 'cancelled'
                  ? 'This count was cancelled. '
                  : 'This count was finished, so nothing more is saved on it. '}
                <TextLink to={reviewPath} size="sm">
                  See the count
                </TextLink>
              </p>
            )}
            <p className={cn(chromeText.xs, 'text-ink3')}>
              Started <Timestamp value={header.started_at} />. Goods sold while you count are not
              taken for a difference: each line is compared with the books as of the moment you
              counted it.
            </p>
            <CountProgress summary={summary} blind={blind} />
            {!closed && (
              <>
                <CountSheetToolbar
                  scan={scan}
                  onScanChange={setScan}
                  onScan={() => {
                    void onScan(scan.trim());
                    setScan('');
                  }}
                  canScan={lines.size === 0 || info.info.size > 0}
                  query={query}
                  onQueryChange={setQuery}
                  summary={summary}
                  view={view}
                  blind={blind}
                  onViewChange={(next) => setView(next)}
                  onFillBlanks={() => setConfirmFill(true)}
                  onAddItem={() => setAdding(true)}
                />
                <SavedNote
                  unsaved={unsaved}
                  stuck={stuck}
                  saving={sheet.saving}
                  problem={sheet.saveError}
                  onRetry={() => void send()}
                />
              </>
            )}
            {scanNote && (
              <p
                role="status"
                className={cn(chromeText.xs, scanNote.bad ? 'text-bad' : 'text-ink2')}
              >
                {scanNote.text}
              </p>
            )}
            {info.error && (
              <InlineLoadFailed
                what="the item names"
                error={info.error.message}
                onRetry={info.retry}
                retryLabel="Retry"
              />
            )}

            {lines.size === 0 ? (
              <ErpEmpty
                className="py-4"
                title="The books have nothing in this warehouse"
                hint="Scan what is on the shelves, or add it with “Add a found item”."
              />
            ) : (
              <CountSheetTable
                lines={visible}
                shown={shown}
                view={view}
                query={query}
                entries={entries}
                packCounts={packCounts}
                drafts={drafts}
                people={people}
                self={viewer.userId ?? ''}
                flash={flash}
                blind={blind}
                closed={closed}
                infoOf={infoOf}
                lineActions={lineActions}
                onShowMore={() => setShown(shown + SHOWN_STEP)}
                onShowAll={
                  query || view
                    ? () => {
                        setQuery('');
                        setView(null);
                      }
                    : undefined
                }
                actions={
                  <ErpSwitch
                    label={
                      <span className="inline-flex items-center gap-1.5">
                        <EyeOffIcon aria-hidden="true" className="size-3.5 text-ink3" />
                        Hide book quantities
                      </span>
                    }
                    checked={blind}
                    disabled={blindSheet}
                    hint={blindSheet ? 'Your company counts blind' : undefined}
                    onChange={(next) => {
                      setBlind(next);
                      if (next && view === 'differences') setView(null);
                    }}
                  />
                }
              />
            )}
            {!closed && (
              <FinishCountPanel
                summary={summary}
                notes={notes}
                onNotes={setTypedNotes}
                error={error}
                finishing={finishing}
                onFinish={() => void finish()}
              />
            )}
          </>
        )}
      </ErpStack>
      <ConfirmDialog
        open={confirmFill}
        title="Mark every blank line as matching?"
        body="Each line not counted yet gets the quantity the books expect. Only do this for shelves you have checked."
        confirmLabel="Fill blanks"
        tone="primary"
        onConfirm={fillBlanks}
        onClose={() => setConfirmFill(false)}
      />
      {askBlank && (
        <BlankLinesSheet
          blank={summary.lines - summary.counted}
          finishing={finishing}
          onFinish={(choice) => void finish(choice)}
          onShow={() => {
            setAskBlank(false);
            setQuery('');
            setView('uncounted');
          }}
          onClose={() => setAskBlank(false)}
        />
      )}
      {adding && (
        <AddFoundItemSheet
          onClose={() => setAdding(false)}
          onAdd={async (productId, variantId) => {
            const tracked = await addItem(productId, variantId);
            const key = lineKey(productId, variantId);
            setAdding(false);
            show(key);
            if (tracked) setNaming(key);
            else window.requestAnimationFrame(() => focusLine(key));
          }}
        />
      )}
      {named && (
        <CountUnitsSheet
          countId={id}
          productId={named.productId}
          variantId={named.variantId}
          name={`${infoOf(named).name}${infoOf(named).variant ? ` · ${infoOf(named).variant}` : ''}`}
          serials={drafts.get(named.key)?.serials ?? named.stored?.serials ?? []}
          batches={drafts.get(named.key)?.batches ?? (named.stored ? named.stored.batches : null)}
          onSave={(counted) => {
            change(new Map([[named.key, counted]]));
            setNaming(null);
          }}
          onClose={() => setNaming(null)}
        />
      )}
      {prompt}
    </ErpPage>
  );
}
