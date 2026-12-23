import { useEffect, useMemo, useRef, useState } from 'react';
import { useNavigate } from 'react-router-dom';
import { ClipboardCheck, EyeOff, ListChecks } from 'lucide-react';
import { chromeText, cn, Skeleton, useToast } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { localIsoDay } from '@erp/kit/days';
import { countOf, formatQuantity } from '@erp/kit/format';
import { str } from '@erp/kit/supplyStock';
import { callErpFunction } from '@erp-platform/api/client';
import { invalidateErpResources, useErpResource } from '@erp-platform/api/useErpResource';
import { useQueryParam } from '@erp/hooks/useQueryParam';
import { useScreenPref } from '@erp/hooks/useScreenPref';
import { ButtonLink } from '@erp/components/ButtonLink';
import { LoadFailed as InlineLoadFailed } from '@erp/components/CommerceBlocks';
import { ErpPage } from '@erp/components/ErpPage';
import { LoadFailed } from '@erp/components/HubParts';
import { ErpEmpty, ErpStack, ErpSwitch } from '@erp/components/PageKit';
import { ConfirmDialog } from '@erp/components/Sheet';
import { useUnsavedChanges } from '@erp/components/UnsavedChanges';
import { refreshStock } from '../fields';
import { useLineFocus } from '../hooks/useLineFocus';
import {
  buildCountItems,
  codeIndex,
  fillBlankCounts,
  filterCountLines,
  isCountType,
  parseCounted,
  summarizeCount,
  type CountLine,
  type CountType,
  type CountView,
  type Entries,
} from '../lib/countSheet';
import {
  enteredPackCounts,
  packCountEntry,
  packCountFields,
  scannedInto,
  type PackCount,
  type PackCounts,
} from '../lib/countPacks';
import { loadCountSheet, loadLineInfo, type LineInfo } from '../lib/countSheetLoad';
import { RecordCountPanel, CountSetupPanel } from './CountSheetForm';
import { CountProgress, CountSheetTable, CountSheetToolbar, SHOWN_STEP } from './CountSheetParts';

const LOADING_INFO: LineInfo = {
  name: 'Loading…',
  variant: '',
  sku: '',
  bin: '',
  codes: [],
  packs: [],
};
const VIEWS: readonly CountView[] = ['uncounted', 'differences'];

/**
 * `/erp/inventory/count`: the count sheet (linear-erp `StockCounts` count
 * dialog). Pick a warehouse and the kind of count; every line it holds lists
 * with what the books expect. Type or scan what is on the shelf (a scan adds
 * one), see the differences as you go, and record the count with
 * `createStockCount` (snapshot = when the sheet loaded). Approving it on its
 * review page posts the differences.
 */
export default function CountSheetPage() {
  const toast = useToast();
  const navigate = useNavigate();
  const [warehouse, setWarehouse] = useQueryParam('warehouse', '');
  const [rawType, setType] = useQueryParam('type', '');
  const type: CountType = isCountType(rawType) ? rawType : 'full_count';
  const [blindPref, setBlind] = useScreenPref<boolean>('blind', false);
  const [rawView, setView] = useQueryParam<CountView>('view', '', { allowed: VIEWS });

  const [entries, setEntries] = useState<Entries>({});
  // Lines counted in packs; their entry is what the packs and loose pieces come to.
  const [packCounts, setPackCounts] = useState<PackCounts>({});
  // When each line was last entered: a sale between loading the sheet and
  // counting that shelf is then not taken for a count difference.
  const [countedAt, setCountedAt] = useState<Readonly<Record<string, string>>>({});
  // Kept across retries: a retry of a count already recorded returns it.
  const attempt = useRef(crypto.randomUUID());
  const [query, setQuery] = useState('');
  const [scan, setScan] = useState('');
  const [scanNote, setScanNote] = useState<{ text: string; bad: boolean } | null>(null);
  const [flash, setFlash] = useState<string | null>(null);
  const [notes, setNotes] = useState('');
  const [countedOn, setCountedOn] = useState(localIsoDay());
  const [shown, setShown] = useState(SHOWN_STEP);
  const [error, setError] = useState<string | null>(null);
  const [saving, setSaving] = useState(false);
  const [pendingWarehouse, setPendingWarehouse] = useState<string | null>(null);
  const [confirmFill, setConfirmFill] = useState(false);

  const sheet = useErpResource(
    warehouse ? `entity:StockLevel:inventory-count-sheet:${warehouse}` : null,
    (signal) => loadCountSheet(warehouse, signal),
  );
  const lines = useMemo(() => sheet.data?.lines ?? [], [sheet.data]);
  // The company's blind counts keep the books from who cannot approve counts.
  const blindSheet = sheet.data?.blind === true;
  const blind = blindPref || blindSheet;
  // A blind sheet has no differences view: it would give the book quantities away.
  const view: CountView = rawView === 'differences' && blind ? '' : rawView;
  const infoKey = lines.length
    ? `entity:Product:inventory-count-names:${warehouse}:${sheet.data?.asOf ?? ''}`
    : null;
  const info = useErpResource(infoKey, (signal) => loadLineInfo(warehouse, lines, signal));
  const infoOf = (line: CountLine): LineInfo => info.data?.get(line.key) ?? LOADING_INFO;
  const byCode = useMemo(() => codeIndex(info.data), [info.data]);

  const summary = useMemo(() => summarizeCount(lines, entries), [lines, entries]);
  const visible = useMemo(
    () =>
      filterCountLines(lines, entries, view, query, (line) => {
        const item = info.data?.get(line.key) ?? LOADING_INFO;
        return `${item.name} ${item.variant} ${item.sku} ${item.bin}`;
      }),
    [lines, entries, view, query, info.data],
  );
  const entered = Object.values(entries).some((v) => v.trim() !== '');
  const dirty = entered || notes.trim() !== '';
  const { register, scrollTo, focusLine, moveFrom, onKeyDown } = useLineFocus(visible);
  const { guard, prompt } = useUnsavedChanges(dirty, {
    title: 'Leave the count?',
    body: entered
      ? 'The quantities you entered have not been recorded.'
      : 'The notes you wrote have not been recorded.',
  });
  const countsPath = erpModulePath('inventory', 'counts');

  useEffect(() => {
    if (!flash) return;
    const timer = window.setTimeout(() => setFlash(null), 1200);
    return () => window.clearTimeout(timer);
  }, [flash]);

  const switchWarehouse = (id: string) => {
    attempt.current = crypto.randomUUID();
    setEntries({});
    setPackCounts({});
    setCountedAt({});
    setScanNote(null);
    setError(null);
    setWarehouse(id);
  };

  const pickWarehouse = (id: string) => {
    if (id === warehouse) return;
    if (entered) {
      setPendingWarehouse(id);
      return;
    }
    switchWarehouse(id);
  };

  const setEntry = (key: string, value: string, packs?: PackCount) => {
    setEntries((current) => ({ ...current, [key]: value }));
    setPackCounts((current) => {
      const next = { ...current };
      if (packs) next[key] = packs;
      else delete next[key];
      return next;
    });
    setCountedAt((current) => {
      const next = { ...current };
      if (value.trim()) next[key] = new Date().toISOString();
      else delete next[key];
      return next;
    });
  };

  const setPacks = (key: string, packs: PackCount) => setEntry(key, packCountEntry(packs), packs);

  const onScan = () => {
    const code = scan.trim();
    if (!code) return;
    const found = byCode.get(code.toLowerCase());
    if (!found) {
      setScanNote({ text: `Nothing in this warehouse has the code ${code}.`, bad: true });
      setScan('');
      return;
    }
    const { key, pack } = found;
    const counting = packCounts[key];
    const current = parseCounted(entries[key]);
    let next = (typeof current === 'number' ? current : 0) + (pack?.units ?? 1);
    if (counting) {
      const packs = scannedInto(counting, pack);
      setPacks(key, packs);
      next = Number(packCountEntry(packs));
    } else {
      setEntry(key, String(next));
    }
    const item = info.data?.get(key);
    setScanNote({
      text: `${item?.name ?? 'Item'}${item?.variant ? ` · ${item.variant}` : ''}: ${formatQuantity(next)}`,
      bad: false,
    });
    setFlash(key);
    setScan('');
    const line = lines.find((l) => l.key === key);
    if (line && !visible.includes(line)) setView(null);
    window.requestAnimationFrame(() => scrollTo(key));
  };

  const fillBlanks = () => {
    const filled = fillBlankCounts(lines, entries);
    setEntries(filled.entries);
    setPackCounts(enteredPackCounts(packCounts, entries));
    setScanNote(
      filled.left > 0
        ? {
            text: `${countOf(filled.left, 'line')} the books hold below zero stayed blank: count ${filled.left === 1 ? 'it' : 'them'}.`,
            bad: false,
          }
        : null,
    );
    setConfirmFill(false);
  };

  const submit = async () => {
    if (!sheet.data) return;
    const built = buildCountItems(lines, entries, type, countedAt, (key) =>
      packCountFields(packCounts[key]),
    );
    if ('error' in built) {
      setError(built.error);
      if (built.key) {
        if (view) setView(null);
        window.requestAnimationFrame(() => built.key && focusLine(built.key));
      }
      return;
    }
    setSaving(true);
    setError(null);
    try {
      const result = await callErpFunction<{ stock_count_id?: string }>('createStockCount', {
        id: attempt.current,
        warehouse_id: warehouse,
        count_type: type,
        status: 'completed',
        items: built.items,
        ...(sheet.data.asOf ? { snapshot_at: sheet.data.asOf } : {}),
        ...(countedOn ? { counted_at: countedOn } : {}),
        ...(notes.trim() ? { notes: notes.trim() } : {}),
      });
      invalidateErpResources('entity:StockCount:');
      refreshStock();
      attempt.current = crypto.randomUUID();
      setEntries({});
      setPackCounts({});
      setCountedAt({});
      setNotes('');
      toast.push(
        `Count recorded: ${countOf(built.items.length, 'line')}. Approve it to post the differences.`,
        'success',
      );
      const id = str(result?.stock_count_id);
      void navigate(id ? erpModulePath('inventory', `counts/${id}`) : countsPath);
    } catch (err) {
      setError(err instanceof Error && err.message ? err.message : 'The count was not recorded.');
    } finally {
      setSaving(false);
    }
  };

  const ready = Boolean(sheet.data) && lines.length > 0;

  return (
    <ErpPage
      icon={ClipboardCheck}
      eyebrow="Inventory"
      title="Count stock"
      description="Count what is on the shelves of one warehouse. Differences post to stock when the count is approved."
      actions={
        <ButtonLink
          to={countsPath}
          icon={<ListChecks className="size-3.5" />}
          onClick={(event) => {
            if (!dirty || event.button !== 0 || event.metaKey || event.ctrlKey || event.shiftKey)
              return;
            event.preventDefault();
            guard(() => void navigate(countsPath));
          }}
        >
          Stock counts
        </ButtonLink>
      }
    >
      <ErpStack>
        <CountSetupPanel
          warehouse={warehouse}
          type={type}
          onWarehouse={pickWarehouse}
          onType={(next) => setType(next === 'full_count' ? null : next)}
        />

        {!warehouse ? (
          <ErpEmpty
            className="py-4"
            icon={<ClipboardCheck />}
            title="Pick the warehouse you are counting"
            hint="Its items list with the quantity the books expect. Count the shelf, not the screen."
          />
        ) : sheet.error && !sheet.data ? (
          <LoadFailed
            title="Could not load the warehouse's stock"
            error={sheet.error}
            onRetry={sheet.reload}
          />
        ) : !sheet.data ? (
          <Skeleton className="h-64" ariaLabel="Loading the count sheet" />
        ) : lines.length === 0 ? (
          <ErpEmpty
            className="py-4"
            title="This warehouse holds no stock yet"
            hint="Receive or adjust stock into it first; a count corrects what the books say it holds."
          />
        ) : (
          <>
            <CountProgress summary={summary} blind={blind} />

            <CountSheetToolbar
              scan={scan}
              onScanChange={setScan}
              onScan={onScan}
              canScan={Boolean(info.data)}
              query={query}
              onQueryChange={setQuery}
              summary={summary}
              view={view}
              blind={blind}
              onViewChange={(next) => setView(next)}
              onFillBlanks={() => setConfirmFill(true)}
            />
            {scanNote && (
              <p
                role="status"
                className={cn(chromeText.xs, scanNote.bad ? 'text-bad' : 'text-ink2')}
              >
                {scanNote.text}
              </p>
            )}
            {info.error && !info.data && (
              <InlineLoadFailed
                what="the item names"
                error={info.error}
                onRetry={info.reload}
                retryLabel="Retry"
              />
            )}
            {!sheet.data.complete && (
              <p className={cn(chromeText.xs, 'text-warn')}>
                {`Only the first ${countOf(lines.length, 'line')} of this warehouse were loaded. Use a cycle count for the rest.`}
              </p>
            )}

            <CountSheetTable
              lines={visible}
              shown={shown}
              view={view}
              query={query}
              entries={entries}
              flash={flash}
              blind={blind}
              infoOf={infoOf}
              registerInput={register}
              packCounts={packCounts}
              onEntry={setEntry}
              onPacks={setPacks}
              onKeyDown={onKeyDown}
              onSame={(line) => {
                setEntry(line.key, String(line.expected));
                moveFrom(line.key, 1);
              }}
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
                      <EyeOff aria-hidden="true" className="size-3.5 text-ink3" />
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

            <RecordCountPanel
              type={type}
              summary={summary}
              countedOn={countedOn}
              onCountedOn={setCountedOn}
              notes={notes}
              onNotes={setNotes}
              error={error}
              saving={saving}
              canRecord={ready && Boolean(info.data)}
              onRecord={() => void submit()}
            />
          </>
        )}
      </ErpStack>
      <ConfirmDialog
        open={pendingWarehouse !== null}
        title="Count another warehouse?"
        body="The quantities you entered belong to this warehouse. Switching clears them."
        confirmLabel="Switch and clear"
        onConfirm={() => {
          if (pendingWarehouse !== null) switchWarehouse(pendingWarehouse);
          setPendingWarehouse(null);
        }}
        onClose={() => setPendingWarehouse(null)}
      />
      <ConfirmDialog
        open={confirmFill}
        title="Mark every blank line as matching?"
        body="Each line not counted yet gets the quantity the books expect. Only do this for shelves you have checked."
        confirmLabel="Fill blanks"
        tone="primary"
        onConfirm={fillBlanks}
        onClose={() => setConfirmFill(false)}
      />
      {prompt}
    </ErpPage>
  );
}
