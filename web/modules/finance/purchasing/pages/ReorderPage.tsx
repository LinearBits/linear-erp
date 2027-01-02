import { useMemo, useRef, useState } from 'react';
import { ClipboardPlusIcon, PackageCheckIcon, RefreshCcwIcon } from 'lucide-react';
import { Btn, chromeText, cn, EmptyState, Skeleton, useToast } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { countOf, formatCount, formatMoney } from '@erp/kit/format';
import { str } from '@erp/kit/supplyStock';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { ErpApiError } from '@erp-platform/api/http';
import { useErpCan, useErpCurrency } from '@erp/hooks/useErpSession';
import { useScreenPref } from '@erp/hooks/useScreenPref';
import { StatTile } from '@erp/components/charts/StatParts';
import { KpiStripSkeleton, LoadFailed as LoadNotice } from '@erp/components/CommerceBlocks';
import { ErpFormError } from '@erp/components/ErpFormError';
import { ErpPage } from '@erp/components/ErpPage';
import { KpiRow, LoadFailed, SearchField } from '@erp/components/HubParts';
import { LogicFlowButton } from '@erp/components/LogicFlowButton';
import { ErpStack, ErpSwitch, ErpToolbar } from '@erp/components/PageKit';
import { RefreshButton } from '@erp/components/RefreshButton';
import { useUnsavedChanges } from '@erp/components/UnsavedChanges';
import { PanelLink } from '../components/parts';
import { ReorderGroup, type Drafted } from '../components/ReorderGroup';
import { TransferSuggestions } from '../components/TransferSuggestions';
import { errorText } from '../lib/format';
import {
  draftLines,
  groupBySupplier,
  groupKey,
  hasEdits,
  isCovered,
  linesTotal,
  suggestionLabel,
  visibleGroups,
  type DraftLine,
  type SupplierGroup,
} from '../lib/reorder';
import { refreshPurchasing } from '../lib/refresh';
import { draftReorder, loadReorder } from '../lib/reorderData';
import { supplierProblem } from '../lib/supplierProblem';

/** The key of the error and of the request while every order is drafted at once. */
const ALL = 'all';

/**
 * `/erp/purchasing/reorder`: what is low (`getReorderPlan`). First what another
 * warehouse can spare, as transfers to start; then what to buy, grouped into
 * one order for each supplier and warehouse, in the supplier's packs and at
 * its listed price, or at the product's cost where there is none. Draft one
 * order, or all of them at once.
 */
export default function ReorderPage() {
  const toast = useToast();
  const currency = useErpCurrency();
  const can = useErpCan();
  const canOpenProduct = can('product:view');
  const data = useErpResource('entity:StockLevel:purchasing-reorder', loadReorder);
  const suggestions = useMemo(() => data.data?.suggestions ?? [], [data.data]);
  const transfers = data.data?.transfers ?? [];
  const groups = useMemo(() => groupBySupplier(suggestions), [suggestions]);
  const [unpicked, setUnpicked] = useState<ReadonlySet<string>>(new Set());
  const [quantities, setQuantities] = useState<Record<string, string>>({});
  const [costs, setCosts] = useState<Record<string, string>>({});
  const edits = useMemo(() => ({ unpicked, quantities, costs }), [unpicked, quantities, costs]);
  /** The supplier picked for each group without a usual one. */
  const [chosen, setChosen] = useState<Record<string, string>>({});
  const [drafted, setDrafted] = useState<Record<string, readonly Drafted[]>>({});
  const drafting = useRef(false);
  const [retry, setRetry] = useState<{
    readonly key: string;
    readonly requestId: string;
    readonly lines: readonly DraftLine[];
    readonly groups: readonly SupplierGroup[];
  } | null>(null);
  const retryKey = retry?.key ?? null;
  const [busy, setBusy] = useState<string | null>(null);
  const [query, setQuery] = useState('');
  const [error, setError] = useState<{ readonly group: string; readonly message: string } | null>(
    null,
  );
  const [showCovered, setShowCovered] = useScreenPref<boolean>('show-covered', true);

  const supplierOf = (group: SupplierGroup) => group.supplierId || chosen[group.key] || '';
  const linesOf = (group: SupplierGroup) =>
    draftLines(group.suggestions, edits, supplierOf(group)).lines;
  const term = query.trim().toLowerCase();
  const matching = groups.filter(
    (group) =>
      !term ||
      [
        str(data.data?.vendors.get(group.supplierId)?.['name']),
        data.data?.warehouses.get(group.warehouseId) ?? '',
        ...group.suggestions.flatMap((s) => [suggestionLabel(s), s.sku]),
      ].some((value) => value.toLowerCase().includes(term)),
  );
  const waiting = matching.filter((group) => !drafted[group.key]);
  const toOrder = waiting.flatMap(linesOf);
  const partialCost = toOrder.some(
    (line) => line.unit_price === undefined && line.pack_price === undefined,
  );
  const readError = data.error ?? data.lastError ?? null;
  const stale = data.loading || !data.data || Boolean(readError);
  const frozen = stale || busy !== null || retryKey !== null;
  const orderable = waiting.filter(
    (group) =>
      supplierOf(group) &&
      !supplierProblem(data.data?.vendors.get(group.supplierId)) &&
      linesOf(group).length > 0,
  );
  const covered = useMemo(() => suggestions.filter(isCovered).length, [suggestions]);
  const supplierCount = new Set(suggestions.map((s) => s.supplierId).filter(Boolean)).size;
  // Items open orders already cover need nothing ordered: hiding them leaves the draft unchanged.
  const shownGroups = visibleGroups(matching, showCovered);
  useUnsavedChanges(
    retryKey !== null || hasEdits(suggestions, edits, new Set(Object.keys(drafted))),
  );

  const pick = (keys: readonly string[], on: boolean) =>
    setUnpicked((current) => {
      const next = new Set(current);
      for (const key of keys) {
        if (on) next.delete(key);
        else next.add(key);
      }
      return next;
    });

  // A refresh re-reads the plan: edits already drafted into an order are dropped.
  const refresh = () => {
    if (drafting.current || retryKey || data.loading) return;
    const done = new Set(
      groups.filter((g) => drafted[g.key]).flatMap((g) => g.suggestions.map((s) => s.key)),
    );
    if (done.size > 0) {
      const keep = (typed: Record<string, string>) =>
        Object.fromEntries(Object.entries(typed).filter(([key]) => !done.has(key)));
      setQuantities(keep);
      setCosts(keep);
      setUnpicked((current) => new Set([...current].filter((key) => !done.has(key))));
    }
    setDrafted({});
    setError(null);
    data.reload();
  };

  const draft = async (key: string, chosenGroups: readonly SupplierGroup[]) => {
    const lines = retry?.lines ?? chosenGroups.flatMap(linesOf);
    if (
      lines.length === 0 ||
      drafting.current ||
      busy !== null ||
      !currency ||
      stale ||
      (retryKey && retryKey !== key)
    )
      return;
    drafting.current = true;
    // Kept after a failure: trying again returns the orders a lost reply already drafted.
    const requestId = retry?.requestId ?? crypto.randomUUID();
    const submitted = retry?.groups ?? chosenGroups;
    setBusy(key);
    setError(null);
    try {
      const result = await draftReorder(requestId, lines);
      setRetry(null);
      const done: Record<string, readonly Drafted[]> = {};
      for (const group of submitted) {
        const orders = result.orders.filter(
          (o) =>
            groupKey(o.supplier_id, o.warehouse_id ?? '') ===
            groupKey(supplierOf(group), group.warehouseId),
        );
        if (orders.length)
          done[group.key] = orders.map((order) => ({ id: order.id, number: order.order_number }));
      }
      setDrafted((current) => ({ ...current, ...done }));
      refreshPurchasing();
      const left = (result.skipped ?? []).map((s) => {
        const supplier = str(data.data?.vendors.get(s.supplier_id ?? '')?.['name']);
        return key === ALL && supplier ? `${supplier} (${s.reason})` : s.reason;
      });
      if (left.length > 0) setError({ group: key, message: `Not drafted: ${left.join('; ')}.` });
      else if (result.orders.reduce((count, order) => count + order.lines, 0) < lines.length)
        setError({
          group: key,
          message:
            'Some lines were not drafted. Review the orders and refresh the stock plan before trying again.',
        });
      const [first] = result.orders;
      if (first)
        toast.push(
          result.orders.length === 1
            ? `Draft ${first.order_number || 'purchase order'} created with ${countOf(first.lines, 'line')}`
            : `${countOf(result.orders.length, 'draft order')} created`,
          'success',
        );
    } catch (err) {
      if (err instanceof ErpApiError && err.status >= 400 && err.status < 500) {
        setRetry(null);
      } else {
        setRetry({ key, requestId, lines, groups: submitted });
      }
      setError({ group: key, message: errorText(err, 'The purchase order was not drafted.') });
    } finally {
      drafting.current = false;
      setBusy(null);
    }
  };

  return (
    <ErpPage
      icon={RefreshCcwIcon}
      eyebrow="Purchasing"
      title="Reorder suggestions"
      description="What is running low, what another warehouse can send, and what to order from whom."
      actions={
        <>
          <LogicFlowButton
            target={{
              kind: 'rule',
              id: 'inventory.reorder.policy',
              title: 'Reorder policy',
            }}
          >
            Reorder policy flow
          </LogicFlowButton>
          {orderable.length > 1 && (
            <Btn
              variant="primary"
              size="sm"
              loading={busy === ALL}
              disabled={
                stale ||
                (busy !== null && busy !== ALL) ||
                !currency ||
                Boolean(retryKey && retryKey !== ALL)
              }
              icon={<ClipboardPlusIcon className="size-3.5" />}
              onClick={() => void draft(ALL, orderable)}
            >
              {`Draft all ${formatCount(orderable.length)} orders`}
            </Btn>
          )}
          <RefreshButton
            loading={data.loading || busy !== null}
            disabled={data.loading || busy !== null || Boolean(retryKey)}
            updatedAt={data.updatedAt}
            onClick={refresh}
          />
        </>
      }
    >
      <ErpStack>
        {error?.group === ALL && <ErpFormError>{error.message}</ErpFormError>}
        {retryKey && (
          <p role="status" className={cn(chromeText.sm, 'text-ink2')}>
            Retry the same draft to confirm whether it was saved before changing your selection.
          </p>
        )}
        {!data.data && !data.error ? (
          <KpiStripSkeleton count={4} />
        ) : (
          <KpiRow
            label="Reorder summary"
            busy={data.loading}
            className="sm:grid-cols-2 lg:grid-cols-4"
          >
            <StatTile
              label="Low or out"
              value={data.data ? formatCount(data.data.count) : '—'}
              hint="At or below the reorder level"
              tone={(data.data?.count ?? 0) > 0 ? 'warn' : data.data ? 'good' : 'neutral'}
              to={erpModulePath('inventory', 'low-stock')}
            />
            <StatTile
              label="To order"
              value={formatCount(toOrder.length)}
              hint={countOf(supplierCount, 'supplier')}
            />
            <StatTile
              label="Estimated cost"
              value={partialCost ? '—' : formatMoney(linesTotal(toOrder), currency)}
              hint={partialCost ? 'Some prices are unknown' : 'At the supplier’s price, else cost'}
            />
            <StatTile
              label="Already on order"
              value={formatCount(covered)}
              hint="Covered by open purchase orders"
              tone={covered > 0 ? 'good' : 'neutral'}
            />
          </KpiRow>
        )}
        {readError && data.data && (
          <LoadNotice
            quiet
            what="the latest stock levels"
            error={readError}
            onRetry={data.reload}
          />
        )}
        {data.error && !data.data ? (
          <LoadFailed
            title="Could not work out what to reorder."
            error={data.error}
            onRetry={data.reload}
          />
        ) : !data.data ? (
          <Skeleton className="h-64" ariaLabel="Loading suggestions" />
        ) : suggestions.length === 0 && transfers.length === 0 ? (
          <div className="rounded-[var(--radius)] border border-dashed border-edge2 bg-panel">
            <EmptyState
              className="py-12"
              icon={<PackageCheckIcon />}
              title="Nothing needs reordering"
              hint="Every tracked item is above its reorder level. Set levels on a product, or for each warehouse on its Stock tab."
              action={
                canOpenProduct ? (
                  <PanelLink to={erpModulePath('catalog', 'products')}>Products</PanelLink>
                ) : undefined
              }
            />
          </div>
        ) : (
          <ErpStack tight>
            {transfers.length > 0 && (
              <TransferSuggestions
                groups={transfers}
                warehouses={data.data.warehouses}
                canTransfer={!frozen && can('stocktransfer:create')}
                canOpenProduct={canOpenProduct}
              />
            )}
            {suggestions.length > 0 && (
              <ErpToolbar
                sticky
                label="Reorder view"
                start={
                  <>
                    <SearchField
                      label="Find reorder groups"
                      placeholder="Item, SKU, supplier or warehouse"
                      value={query}
                      onChange={(value) => {
                        if (!frozen) setQuery(value);
                      }}
                      onClear={() => {
                        if (!frozen) setQuery('');
                      }}
                      className="w-64 max-w-full"
                    />
                    <span className={cn(chromeText.xs, 'text-ink3 tabular-nums')}>
                      {`${countOf(shownGroups.length, 'group')} · ${countOf(toOrder.length, 'line')} to order`}
                    </span>
                  </>
                }
                end={
                  <ErpSwitch
                    label="Show items already on order"
                    checked={showCovered}
                    onChange={setShowCovered}
                    disabled={covered === 0}
                  />
                }
              />
            )}
            {suggestions.length > 0 && shownGroups.length === 0 ? (
              <div className="rounded-[var(--radius)] border border-dashed border-edge2 bg-panel">
                {term ? (
                  <EmptyState
                    title="No matching groups"
                    action={
                      <Btn size="xs" onClick={() => setQuery('')}>
                        Clear search
                      </Btn>
                    }
                  />
                ) : (
                  <EmptyState
                    icon={<PackageCheckIcon />}
                    title="Everything low is already on order"
                    hint="Show the items already on order to review them."
                    action={
                      <Btn size="xs" onClick={() => setShowCovered(true)}>
                        Show items on order
                      </Btn>
                    }
                  />
                )}
              </div>
            ) : (
              shownGroups.map(({ group, rows }) => (
                <ReorderGroup
                  key={group.key}
                  group={group}
                  rows={rows}
                  vendor={data.data?.vendors.get(group.supplierId)}
                  warehouseName={data.data?.warehouses.get(group.warehouseId) ?? ''}
                  currency={currency}
                  edits={edits}
                  chosen={chosen[group.key] ?? ''}
                  drafted={drafted[group.key]}
                  error={error?.group === group.key ? error.message : null}
                  busy={busy === group.key}
                  blocked={
                    stale ||
                    (busy !== null && busy !== group.key) ||
                    Boolean(retryKey && retryKey !== group.key)
                  }
                  frozen={frozen}
                  onChoose={(id) => setChosen((current) => ({ ...current, [group.key]: id }))}
                  onPick={(key, on) => pick([key], on)}
                  onSelect={pick}
                  onQuantity={(k, value) =>
                    setQuantities((current) => ({ ...current, [k]: value }))
                  }
                  onCost={(k, value) => setCosts((current) => ({ ...current, [k]: value }))}
                  onDraft={() => void draft(group.key, [group])}
                  canOpenProduct={canOpenProduct}
                />
              ))
            )}
          </ErpStack>
        )}
      </ErpStack>
    </ErpPage>
  );
}
