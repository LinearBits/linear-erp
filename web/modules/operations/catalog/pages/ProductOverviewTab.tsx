import { useMemo, useState } from 'react';
import { Link } from 'react-router-dom';
import { ChevronRightIcon, HistoryIcon, Undo2Icon } from 'lucide-react';
import {
  Btn,
  chromeText,
  cn,
  ConfirmDialog,
  EmptyState,
  focusRing,
  useToast,
} from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import type { ErpRecord } from '@erp/kit/entity';
import { countOf, formatMoney, formatQuantity } from '@erp/kit/format';
import { num, str } from '@erp/kit/supplyStock';
import { callErpFunction } from '@erp-platform/api/client';
import { invalidateErpResources, useErpResource } from '@erp-platform/api/useErpResource';
import { useErpCan } from '@erp/hooks/useErpSession';
import { useFieldShown } from '@erp/hooks/useRoleView';
import { CustomFieldsSection } from '@erp/components/CustomFields';
import { RecordPanels } from '@erp/components/RecordExtensions';
import { ErpPanel } from '@erp/components/ErpPage';
import { ErpGrid, SplitView } from '@erp/components/PageKit';
import { describeFields, readHistory, type ProductTab } from '../lib/product';
import {
  DetailRow,
  EntryMeta,
  latestShown,
  PanelError,
  PanelSkeleton,
  Timeline,
  type TimelineEntry,
} from './ProductDetailParts';
import { RecentFlowPanel } from './ProductMovementsTab';
import { ProductPacksPanel } from './ProductPacksPanel';
import { NoStock, StockByWarehousePanel } from './ProductStockTab';

type HistoryEntry = ReturnType<typeof readHistory>['entries'][number];

/**
 * The product's latest edits (`productEditHistory`); an editor can roll the
 * product or variant back to how it was before any edit but a rollback.
 */
function EditHistoryPanel({ productId }: { readonly productId: string }) {
  const toast = useToast();
  const can = useErpCan();
  const canRollBack = can('product:edit');
  const [target, setTarget] = useState<HistoryEntry | null>(null);
  const [busy, setBusy] = useState(false);
  const history = useErpResource(`entity:Product:history:${productId}`, async (signal) =>
    readHistory(
      await callErpFunction<unknown>(
        'productEditHistory',
        { action: 'list', product_id: productId },
        signal,
      ),
    ),
  );
  const entries = useMemo<TimelineEntry[]>(
    () =>
      (history.data?.entries ?? []).slice(0, HISTORY_SHOWN).map((e) => ({
        id: e.id,
        title: (
          <>
            {e.rollback ? 'Rolled back' : describeFields(e.fields)}
            {e.variant && <span className="text-ink3"> · variant</span>}
          </>
        ),
        meta: <EntryMeta at={e.at} show="relative" details={[e.by, e.reason]} />,
        ...(canRollBack && !e.rollback && e.id
          ? {
              action: (
                <Btn
                  size="xs"
                  variant="ghost"
                  className="mt-0.5"
                  icon={<Undo2Icon className="size-3" />}
                  onClick={() => setTarget(e)}
                >
                  Roll back to before this change
                </Btn>
              ),
            }
          : {}),
      })),
    [history.data, canRollBack],
  );
  const rollBack = async () => {
    if (!target || busy) return;
    setBusy(true);
    try {
      await callErpFunction('productEditHistory', { action: 'rollback', history_id: target.id });
      invalidateErpResources(`entity:Product:history:${productId}`);
      invalidateErpResources(`entity:Product:detail:${productId}`);
      invalidateErpResources(`entity:Product:stats:${productId}`);
      invalidateErpResources(`entity:Product:packs:${productId}`);
      invalidateErpResources('entity:Product:grid:');
      invalidateErpResources('entity:Product:count:');
      invalidateErpResources(`entity:PriceHistory:product:${productId}`);
      if (target.variant) invalidateErpResources('entity:ProductVariant:');
      toast.push(
        target.variant ? 'The variant was rolled back.' : 'The product was rolled back.',
        'success',
      );
      setTarget(null);
    } catch (err) {
      toast.push(
        err instanceof Error && err.message ? err.message : 'The change was not rolled back.',
        'error',
      );
    } finally {
      setBusy(false);
    }
  };
  return (
    <ErpPanel
      title="Edit history"
      count={history.data ? history.data.total : undefined}
      description={
        history.data && history.data.total > entries.length
          ? latestShown(entries.length)
          : undefined
      }
    >
      {history.error ? (
        <PanelError what="the history" error={history.error} onRetry={history.reload} />
      ) : !history.data ? (
        <PanelSkeleton />
      ) : entries.length === 0 ? (
        <EmptyState
          icon={<HistoryIcon />}
          title="No edits yet"
          hint="Saves to the product and its variants list here."
        />
      ) : (
        <Timeline label="Edits, newest first" entries={entries} />
      )}
      <ConfirmDialog
        open={target !== null}
        title="Roll back this change?"
        body={`The ${target?.variant ? 'variant' : 'product'} goes back to exactly how it was before this save (${target ? describeFields(target.fields).toLowerCase() : ''}), so anything changed on it since then is undone too. The rollback is added to the history.`}
        confirmLabel="Roll back"
        busyLabel="Rolling back…"
        busy={busy}
        onConfirm={() => void rollBack()}
        onClose={() => setTarget(null)}
      />
    </ErpPanel>
  );
}

const HISTORY_SHOWN = 8;

const SHORTCUTS: readonly { readonly tab: ProductTab; readonly label: string }[] = [
  { tab: 'variants', label: 'Variants and their stock' },
  { tab: 'movements', label: 'Every movement' },
  { tab: 'suppliers', label: 'Who it was bought from, at what price' },
  { tab: 'pricing', label: 'Prices, margin and price changes' },
];

/** The inspector: reference facts, the long description, and doors to the other tabs. */
function ProductFacts({
  product,
  refs,
  stocked,
  movementsVisible,
  currency,
  onOpenTab,
}: {
  readonly product: ErpRecord;
  readonly refs: ReadonlyMap<string, string> | undefined;
  readonly stocked: boolean;
  readonly movementsVisible: boolean;
  readonly currency: string | undefined;
  readonly onOpenTab: (tab: ProductTab) => void;
}) {
  const can = useErpCan();
  const supplierId = str(product['supplier_id']);
  const shown = useFieldShown();
  const cost = num(product['cost_price']);
  const reorder = num(product['reorder_level']);
  const leadDays = num(product['lead_time_days']);
  const description = str(product['description']);
  const tracks = [
    product['track_serial_numbers'] === true && 'Serials',
    product['track_batches'] === true && 'Batches',
  ]
    .filter(Boolean)
    .join(', ');
  return (
    <>
      <dl className="m-0 divide-y divide-edge px-3 py-1">
        <DetailRow label="Barcode">{str(product['barcode']) || '—'}</DetailRow>
        <DetailRow label="Brand">{refs?.get('Brand') ?? '—'}</DetailRow>
        <DetailRow label="Supplier">
          {supplierId && can('vendor:view') ? (
            <Link
              to={erpModulePath('purchasing', `suppliers/${supplierId}`)}
              className={cn(focusRing, 'text-[var(--eh-ink,var(--accent))] hover:underline')}
            >
              {refs?.get('Vendor') ?? 'Supplier'}
            </Link>
          ) : (
            (refs?.get('Vendor') ?? '—')
          )}
        </DetailRow>
        {shown('product', 'cost_price') && (
          <DetailRow label="Cost">{cost > 0 ? formatMoney(cost, currency) : '—'}</DetailRow>
        )}
        <DetailRow label="Reorder at">{reorder > 0 ? formatQuantity(reorder) : '—'}</DetailRow>
        <DetailRow label="Lead time">{leadDays > 0 ? countOf(leadDays, 'day') : '—'}</DetailRow>
        <DetailRow label="Tracks">{tracks || (stocked ? 'Quantity' : '—')}</DetailRow>
      </dl>
      {description && (
        <p
          className={cn(
            chromeText.sm,
            'border-t border-edge px-3 py-2 whitespace-pre-line text-ink2',
          )}
        >
          {description}
        </p>
      )}
      <div className="border-t border-edge" data-print="hide">
        <h3 className={cn(chromeText.xs, 'px-3 pt-2 font-semibold text-ink3')}>Shortcuts</h3>
        <ul className="flex flex-col divide-y divide-edge" aria-label="Shortcuts">
          {SHORTCUTS.filter((link) => link.tab !== 'movements' || movementsVisible).map((link) => (
            <li key={link.tab}>
              <button
                tabIndex={0}
                type="button"
                onClick={() => onOpenTab(link.tab)}
                className={cn(
                  chromeText.sm,
                  focusRing,
                  'flex w-full items-center justify-between gap-2 px-3 py-2 text-start text-ink2 hover:bg-panel2 hover:text-ink',
                )}
              >
                {link.label}
                <ChevronRightIcon
                  aria-hidden="true"
                  className="size-3.5 shrink-0 text-ink3 rtl:-scale-x-100"
                />
              </button>
            </li>
          ))}
        </ul>
      </div>
    </>
  );
}

/** The overview: stock and its recent flow, edits, and the product's facts beside them. */
export function ProductOverviewTab({
  product,
  refs,
  stocked,
  stockVisible,
  movementsVisible,
  currency,
  onOpenTab,
}: {
  readonly product: ErpRecord;
  readonly refs: ReadonlyMap<string, string> | undefined;
  readonly stocked: boolean;
  readonly stockVisible: boolean;
  /** Stock is shown and the viewer may read stock movements. */
  readonly movementsVisible: boolean;
  readonly currency: string | undefined;
  readonly onOpenTab: (tab: ProductTab) => void;
}) {
  const id = String(product.id);
  return (
    <SplitView
      inspectorTitle="Details"
      inspectorResetKeys={[id]}
      width="20rem"
      inspector={
        <ProductFacts
          product={product}
          refs={refs}
          stocked={stocked}
          movementsVisible={movementsVisible}
          currency={currency}
          onOpenTab={onOpenTab}
        />
      }
    >
      <ErpGrid min="22rem" align="start">
        {stockVisible ? (
          <>
            <StockByWarehousePanel product={product} />
            {movementsVisible && <RecentFlowPanel productId={id} />}
          </>
        ) : (
          <NoStock stocked={stocked} />
        )}
        <CustomFieldsSection entity="Product" record={product} permission="product:edit" />
        <RecordPanels entity="Product" record={product} />
        {stocked && <ProductPacksPanel key={id} product={product} currency={currency} />}
        <EditHistoryPanel productId={id} />
      </ErpGrid>
    </SplitView>
  );
}
