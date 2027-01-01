import type { ReactNode } from 'react';
import { RotateCcwIcon } from 'lucide-react';
import { Btn, chromeText, cn, Skeleton } from '@linearbits/sdk/ui';
import type { ErpRecord } from '@erp/kit/entity';
import { getEntity } from '@erp-platform/api/client';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { LoadFailed } from '@erp/components/CommerceBlocks';
import { PanelBoundary } from '@erp/components/PanelBoundary';
import { PrintPreviewPanel } from '@erp/components/PrintHtmlPreview';
import { Sheet } from '@erp/components/Sheet';
import { listOfflineEntries, unsyncedCount } from '../lib/offlineQueue';
import { OfflineQueueSheet } from './OfflineQueueSheet';
import { PrintedReceipt } from './PrintedReceipt';
import { ReceiptSummary } from './ReceiptSheet';
import type { TillTenders } from '../lib/posApi';
import type { TillOrderRef } from '../lib/tillOrders';
import { ReturnSheet, type ExchangeCreditSelection } from './ReturnSheet';
import { ShiftReportSheet } from './ShiftReportSheet';
import { TillOrdersSheet } from './TillOrdersSheet';
import { CashSheet, CloseTillSheet } from './TillSheets';

/** A drawer or back-office panel opened from the till's menus. */
export type TillPanel =
  | {
      readonly kind: 'return';
      /** Opens on this sale instead of asking which. */
      readonly saleId?: string | undefined;
    }
  | { readonly kind: 'cash'; readonly direction: 'in' | 'out' }
  | { readonly kind: 'close' }
  | { readonly kind: 'x-report' }
  | { readonly kind: 'last-receipt' }
  | { readonly kind: 'offline-queue' }
  /** Orders to take money for and goods set aside; opens on `start` right after it was made. */
  | {
      readonly kind: 'orders';
      readonly start?: TillOrderRef | undefined;
      readonly startPaid?: string | undefined;
    };

const TILL_PANELS: ReadonlySet<string> = new Set([
  'return',
  'cash',
  'close',
  'x-report',
  'last-receipt',
  'offline-queue',
  'orders',
] satisfies TillPanel['kind'][]);

export function isTillPanel(panel: { readonly kind: string }): panel is TillPanel {
  return TILL_PANELS.has(panel.kind);
}

/**
 * Keeps a panel that fails to render from taking the till (and its cart)
 * with it: the failure opens in a sheet where the panel stood, with "Try
 * again" and a way to close the panel.
 */
export function PanelGuard({
  panel,
  onClose,
  children,
}: {
  readonly panel: string | undefined;
  readonly onClose: () => void;
  readonly children: ReactNode;
}) {
  return (
    <PanelBoundary
      what="this panel"
      resetKeys={[panel]}
      fallback={(retry) => (
        <Sheet
          open
          onClose={onClose}
          title="Could not show this panel"
          footer={
            <>
              <Btn onClick={onClose}>Close the panel</Btn>
              <Btn variant="primary" icon={<RotateCcwIcon className="size-3.5" />} onClick={retry}>
                Try again
              </Btn>
            </>
          }
        >
          <p className={cn(chromeText.sm, 'text-ink2')}>
            The sale is kept: close the panel and carry on, or try again.
          </p>
        </Sheet>
      )}
    >
      {children}
    </PanelBoundary>
  );
}

function LastReceiptSheet({
  saleId,
  currency,
  onClose,
}: {
  readonly saleId: string;
  readonly currency: string;
  readonly onClose: () => void;
}) {
  const sale = useErpResource(`entity:Sale:record:${saleId}`, (signal) =>
    getEntity('Sale', saleId, signal),
  );
  return (
    <Sheet open size="xl" onClose={onClose} title="Last receipt" subtitle="Preview or print a copy">
      <div className="grid items-start gap-5 @2xl:grid-cols-[minmax(0,1fr)_minmax(0,1fr)]">
        <div>
          {sale.error && !sale.data ? (
            <LoadFailed what="this sale" error={sale.error} onRetry={sale.reload} />
          ) : !sale.data ? (
            <Skeleton className="h-72 w-full" ariaLabel="Loading the sale" />
          ) : (
            <ReceiptSummary sale={sale.data} currency={currency} />
          )}
        </div>
        <PrintPreviewPanel badge="Receipt">
          <PrintedReceipt saleId={saleId} />
        </PrintPreviewPanel>
      </div>
    </Sheet>
  );
}

/** The return, cash, close, last-receipt, and offline-queue panels of the till on `session`. */
export function TillPanels({
  panel,
  session,
  currency,
  accepted,
  online = true,
  lastSaleId,
  onStartExchange,
  onClose,
  onTillClosed,
  onOfflineCount,
}: {
  readonly panel: TillPanel;
  readonly session: ErpRecord;
  readonly currency: string;
  /** The ways the shop takes money at the till. */
  readonly accepted?: TillTenders | null | undefined;
  readonly online?: boolean | undefined;
  readonly lastSaleId: string;
  readonly onStartExchange?: ((credit: ExchangeCreditSelection) => void) | undefined;
  readonly onClose: () => void;
  readonly onTillClosed: (closed: ErpRecord) => void;
  readonly onOfflineCount: (count: number) => void;
}) {
  switch (panel.kind) {
    case 'return':
      return (
        <ReturnSheet
          session={session}
          currency={currency}
          initialSaleId={panel.saleId}
          onStartExchange={onStartExchange}
          onSavedOffline={() =>
            void listOfflineEntries(String(session['register_id'] ?? '')).then((rows) =>
              onOfflineCount(unsyncedCount(rows)),
            )
          }
          onClose={onClose}
        />
      );
    case 'cash':
      return <CashSheet session={session} direction={panel.direction} onClose={onClose} />;
    case 'x-report':
      return <ShiftReportSheet session={session} mode="x" currency={currency} onClose={onClose} />;
    case 'close':
      return <CloseTillSheet session={session} onClose={onClose} onClosed={onTillClosed} />;
    case 'last-receipt':
      return lastSaleId ? (
        <LastReceiptSheet saleId={lastSaleId} currency={currency} onClose={onClose} />
      ) : null;
    case 'orders':
      return (
        <TillOrdersSheet
          session={session}
          accepted={accepted}
          online={online}
          start={panel.start}
          startPaid={panel.startPaid}
          onClose={onClose}
        />
      );
    case 'offline-queue':
      return (
        <OfflineQueueSheet session={session} onClose={onClose} onCountChange={onOfflineCount} />
      );
  }
}
