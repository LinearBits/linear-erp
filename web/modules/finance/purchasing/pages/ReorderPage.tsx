import { useMemo, useRef, useState } from 'react';
import { PackageCheck, RefreshCcw } from 'lucide-react';
import { Btn, chromeText, cn, EmptyState, Skeleton, useToast } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { addDays } from '@erp/kit/days';
import { countOf, formatCount, formatMoney } from '@erp/kit/format';
import { str } from '@erp/kit/supplyStock';
import { createPurchaseDraft } from '../lib/createPurchaseDraft';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { useErpCan, useErpCompany } from '@erp/hooks/useErpSession';
import { useScreenPref } from '@erp/hooks/useScreenPref';
import { StatTile } from '@erp/components/charts/StatParts';
import { KpiStripSkeleton, LoadFailed as LoadNotice } from '@erp/components/CommerceBlocks';
import { ErpPage } from '@erp/components/ErpPage';
import { KpiRow, LoadFailed } from '@erp/components/HubParts';
import { ErpStack, ErpSwitch, ErpToolbar } from '@erp/components/PageKit';
import { RefreshButton } from '@erp/components/RefreshButton';
import { useUnsavedChanges } from '@erp/components/UnsavedChanges';
import { PanelLink } from '../components/parts';
import { ReorderGroup, type Drafted } from '../components/ReorderGroup';
import { errorText } from '../lib/format';
import {
  draftLines,
  groupBySupplier,
  hasEdits,
  isCovered,
  orderDay,
  linesTotal,
  visibleGroups,
  type SupplierGroup,
} from '../lib/reorder';
import { refreshPurchasing } from '../lib/refresh';
import { loadReorder } from '../lib/reorderData';

/**
 * `/erp/purchasing/reorder`: reorder suggestions (linear-erp
 * `LowStockItemsPanel` → draft PO). Every item at or below its reorder level
 * with a quantity to order (its reorder quantity, up to max stock, or twice
 * the level, less what open orders bring), grouped by usual supplier. Each
 * group becomes one draft purchase order at the supplier's listed price, or
 * the product's cost where there is none.
 */
export default function ReorderPage() {
  const toast = useToast();
  const company = useErpCompany();
  const currency = company?.currency;
  const canOpenProduct = useErpCan()('product:view');
  const data = useErpResource('entity:StockLevel:purchasing-reorder', loadReorder);
  const suggestions = useMemo(() => data.data?.suggestions ?? [], [data.data]);
  const groups = useMemo(() => groupBySupplier(suggestions), [suggestions]);
  const [unpicked, setUnpicked] = useState<ReadonlySet<string>>(new Set());
  const [quantities, setQuantities] = useState<Record<string, string>>({});
  const [costs, setCosts] = useState<Record<string, string>>({});
  const [drafted, setDrafted] = useState<Record<string, Drafted>>({});
  const draftIds = useRef(new Map<string, string>());
  const [busy, setBusy] = useState<string | null>(null);
  const [error, setError] = useState<{ readonly group: string; readonly message: string } | null>(
    null,
  );
  const [showCovered, setShowCovered] = useScreenPref<boolean>('show-covered', true);

  const picked = useMemo(
    () =>
      new Set(suggestions.filter((s) => s.quantity > 0 && !unpicked.has(s.key)).map((s) => s.key)),
    [suggestions, unpicked],
  );
  const { lines: toOrder } = useMemo(
    () => draftLines(suggestions, picked, quantities, costs),
    [suggestions, picked, quantities, costs],
  );
  const estimate = linesTotal(toOrder);
  const covered = useMemo(() => suggestions.filter(isCovered).length, [suggestions]);
  const supplierCount = groups.filter((g) => g.supplierId).length;
  // Items open orders already cover need nothing ordered: hiding them leaves the draft unchanged.
  const shownGroups = useMemo(() => visibleGroups(groups, showCovered), [groups, showCovered]);
  const draftedSuppliers = useMemo(
    () => new Set(groups.filter((g) => drafted[g.supplierId || 'none']).map((g) => g.supplierId)),
    [groups, drafted],
  );
  useUnsavedChanges(hasEdits(suggestions, unpicked, quantities, costs, draftedSuppliers));

  const pick = (key: string, on: boolean) =>
    setUnpicked((current) => {
      const next = new Set(current);
      if (on) next.delete(key);
      else next.add(key);
      return next;
    });

  // A refresh re-reads the suggestions: edits already drafted into an order are dropped.
  const refresh = () => {
    const done = new Set(
      groups
        .filter((g) => drafted[g.supplierId || 'none'])
        .flatMap((g) => g.suggestions.map((s) => s.key)),
    );
    if (done.size > 0) {
      const keep = (edits: Record<string, string>) =>
        Object.fromEntries(Object.entries(edits).filter(([key]) => !done.has(key)));
      setQuantities(keep);
      setCosts(keep);
      setUnpicked((current) => new Set([...current].filter((key) => !done.has(key))));
    }
    for (const group of groups) {
      if (drafted[group.supplierId || 'none']) draftIds.current.delete(group.supplierId || 'none');
    }
    setDrafted({});
    setError(null);
    data.reload();
  };

  const draft = async (supplierId: string, group: SupplierGroup) => {
    const { lines, leadTimeDays } = draftLines(group.suggestions, picked, quantities, costs);
    if (lines.length === 0 || busy !== null || !currency) return;
    const groupKey = group.supplierId || 'none';
    const id = draftIds.current.get(groupKey) ?? crypto.randomUUID();
    draftIds.current.set(groupKey, id);
    const today = orderDay(new Date(), company?.timezone);
    setBusy(groupKey);
    setError(null);
    try {
      const order = await createPurchaseDraft(id, {
        supplier_id: supplierId,
        status: 'draft',
        issued_at: today,
        ...(leadTimeDays > 0 ? { expected_at: addDays(today, leadTimeDays) } : {}),
        currency,
        items: lines,
        notes: 'Drafted from reorder suggestions for low stock.',
      });
      const orderId = str(order.id);
      refreshPurchasing();
      setDrafted((current) => ({
        ...current,
        [groupKey]: { id: orderId, number: str(order['order_number']) },
      }));
      toast.push(
        `Draft ${str(order['order_number']) || 'purchase order'} created with ${countOf(lines.length, 'line')}`,
        'success',
      );
    } catch (err) {
      setError({ group: groupKey, message: errorText(err, 'The purchase order was not drafted.') });
    } finally {
      setBusy(null);
    }
  };

  return (
    <ErpPage
      icon={RefreshCcw}
      eyebrow="Purchasing"
      title="Reorder suggestions"
      description="What is running low, how much to order, and from whom. Each supplier's lines become one draft purchase order."
      actions={
        <RefreshButton loading={data.loading} updatedAt={data.updatedAt} onClick={refresh} />
      }
    >
      <ErpStack>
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
              value={formatMoney(estimate, currency)}
              hint="At the supplier’s price, else cost"
            />
            <StatTile
              label="Already on order"
              value={formatCount(covered)}
              hint="Covered by open purchase orders"
              tone={covered > 0 ? 'good' : 'neutral'}
            />
          </KpiRow>
        )}
        {data.error && data.data && (
          <LoadNotice
            quiet
            what="the latest stock levels"
            error={data.error}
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
        ) : suggestions.length === 0 ? (
          <div className="rounded-[var(--radius)] border border-dashed border-edge2 bg-panel">
            <EmptyState
              className="py-12"
              icon={<PackageCheck />}
              title="Nothing needs reordering"
              hint="Every tracked item is above its reorder level. Set reorder levels on products to get suggestions."
              action={
                canOpenProduct ? (
                  <PanelLink to={erpModulePath('catalog', 'products')}>Products</PanelLink>
                ) : undefined
              }
            />
          </div>
        ) : (
          <ErpStack tight>
            {(data.data.lowCut || data.data.onOrderCut) && (
              <p className={cn(chromeText.xs, 'm-0 text-ink3')}>
                {[
                  data.data.lowCut
                    ? `Suggestions cover the first ${formatCount(data.data.read)} of ${formatCount(data.data.count)} items below their reorder level.`
                    : '',
                  data.data.onOrderCut
                    ? 'Not every open purchase order could be read, so some items may already be on order.'
                    : '',
                ]
                  .filter(Boolean)
                  .join(' ')}
              </p>
            )}
            <ErpToolbar
              sticky
              label="Reorder view"
              start={
                <span className={cn(chromeText.xs, 'text-ink3 tabular-nums')}>
                  {`${countOf(suggestions.length, 'item')} · ${countOf(supplierCount, 'supplier')} · ${countOf(toOrder.length, 'line')} to order`}
                </span>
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
            {shownGroups.length === 0 ? (
              <div className="rounded-[var(--radius)] border border-dashed border-edge2 bg-panel">
                <EmptyState
                  icon={<PackageCheck />}
                  title="Everything low is already on order"
                  hint="Show the items already on order to review them."
                  action={
                    <Btn size="xs" onClick={() => setShowCovered(true)}>
                      Show items on order
                    </Btn>
                  }
                />
              </div>
            ) : (
              shownGroups.map(({ group, rows }) => {
                const key = group.supplierId || 'none';
                return (
                  <ReorderGroup
                    key={key}
                    group={group}
                    rows={rows}
                    vendor={data.data?.vendors.get(group.supplierId)}
                    currency={currency}
                    picked={picked}
                    quantities={quantities}
                    costs={costs}
                    drafted={drafted[key]}
                    error={error?.group === key ? error.message : null}
                    busy={busy === key}
                    blocked={busy !== null && busy !== key}
                    onPick={pick}
                    onQuantity={(k, value) =>
                      setQuantities((current) => ({ ...current, [k]: value }))
                    }
                    onCost={(k, value) => setCosts((current) => ({ ...current, [k]: value }))}
                    onDraft={(supplierId, g) => void draft(supplierId, g)}
                    canOpenProduct={canOpenProduct}
                  />
                );
              })
            )}
          </ErpStack>
        )}
      </ErpStack>
    </ErpPage>
  );
}
