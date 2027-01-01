import { useMemo, useState } from 'react';
import {
  ArrowLeftIcon,
  CopyIcon,
  GiftIcon,
  MessageCircleIcon,
  RotateCcwIcon,
  SearchIcon,
} from 'lucide-react';
import { Btn, chromeText, cn, focusRing, Skeleton, TextInput, useToast } from '@linearbits/sdk/ui';
import type { ErpRecord } from '@erp/kit/entity';
import { formatMoney, formatTime } from '@erp/kit/format';
import { listEntities } from '@erp-platform/api/client';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { useErpCompany } from '@erp/hooks/useErpSession';
import { StatusChip } from '@erp/components/CommerceBlocks';
import { Sheet } from '@erp/components/Sheet';
import {
  buildReceiptShareText,
  printGiftReceipt,
  whatsappShareUrl,
  type ShareableReceipt,
} from '../lib/receiptShare';
import { PrintedReceipt } from './PrintedReceipt';
import { saleStatusOption } from './ReceiptSheet';

function shareableFromSale(
  sale: ErpRecord,
  items: readonly ErpRecord[],
  storeName: string,
  currency: string,
): ShareableReceipt {
  const lines = items.map((item) => ({
    name: String(item['product_name'] ?? item['name'] ?? 'Item'),
    quantity: Number(item['quantity']) || 1,
    amount: Number(item['total'] ?? item['line_total'] ?? item['unit_price']) || undefined,
  }));
  return {
    storeName,
    invoiceNumber: String(sale['invoice_number'] ?? sale['sale_number'] ?? ''),
    date: String(sale['created_at'] ?? ''),
    customer: String(sale['customer_name'] ?? '') || undefined,
    total: Number(sale['total']) || 0,
    currency,
    lines,
  };
}

/**
 * Compact Recent Shift Sales Drawer: instant search across the current shift's
 * sales, reprint/email receipt, price-hidden Gift Receipt, digital Copy/WhatsApp
 * share, and 1-click Return or Exchange launch.
 */
export function RecentShiftSalesDrawer({
  session,
  currency,
  onStartReturn,
  onClose,
}: {
  readonly session: ErpRecord;
  readonly currency: string;
  readonly onStartReturn?: ((saleId: string) => void) | undefined;
  readonly onClose: () => void;
}) {
  const toast = useToast();
  const company = useErpCompany();
  const sessionId = String(session.id ?? '');
  const [query, setQuery] = useState('');
  const [selected, setSelected] = useState<ErpRecord | null>(null);
  const [sharingBusy, setSharingBusy] = useState(false);

  const sales = useErpResource(
    sessionId ? `pos:shift-sales:${sessionId}` : null,
    (signal) =>
      listEntities('Sale', {
        filter: { cashier_session_id: sessionId },
        sort: '-created_at',
        size: 50,
        fields: [
          'id',
          'invoice_number',
          'sale_number',
          'customer_name',
          'total',
          'status',
          'payment_method',
          'created_at',
          'items',
        ],
        signal,
      }),
  );

  const filtered = useMemo(() => {
    const q = query.trim().toLowerCase();
    const list = sales.data?.items ?? [];
    if (!q) return list;
    return list.filter((row) => {
      const hay = [
        row['invoice_number'],
        row['sale_number'],
        row['customer_name'],
        row['payment_method'],
        row['status'],
      ]
        .map((v) => String(v ?? ''))
        .join(' ')
        .toLowerCase();
      return hay.includes(q);
    });
  }, [query, sales.data]);

  const money = (n: number) => formatMoney(n, currency || undefined);

  const loadShareable = async (sale: ErpRecord): Promise<ShareableReceipt> => {
    const saleId = String(sale.id ?? '');
    const inlineItems = Array.isArray(sale['items']) ? (sale['items'] as ErpRecord[]) : null;
    const items =
      inlineItems && inlineItems.length > 0
        ? inlineItems
        : (
            await listEntities('SaleItem', {
              filter: { sale_id: saleId },
              size: 50,
              fields: ['product_name', 'quantity', 'unit_price', 'total', 'line_total'],
            })
          ).items;
    return shareableFromSale(sale, items, company?.name || 'Receipt', currency);
  };

  const copyShare = async (sale: ErpRecord) => {
    setSharingBusy(true);
    try {
      const data = await loadShareable(sale);
      await navigator.clipboard?.writeText(buildReceiptShareText(data));
      toast.push('Digital receipt copied to clipboard', 'success');
    } catch {
      toast.push('Could not copy receipt text.', 'warn');
    } finally {
      setSharingBusy(false);
    }
  };

  const openWhatsapp = async (sale: ErpRecord) => {
    setSharingBusy(true);
    try {
      const data = await loadShareable(sale);
      window.open(whatsappShareUrl(buildReceiptShareText(data)), '_blank', 'noopener,noreferrer');
    } catch {
      toast.push('Could not prepare WhatsApp receipt.', 'warn');
    } finally {
      setSharingBusy(false);
    }
  };

  const openGiftReceipt = async (sale: ErpRecord) => {
    setSharingBusy(true);
    try {
      const data = await loadShareable(sale);
      printGiftReceipt(data);
    } catch {
      toast.push('Could not build gift receipt.', 'warn');
    } finally {
      setSharingBusy(false);
    }
  };

  return (
    <Sheet
      open
      size="lg"
      onClose={onClose}
      title={selected ? `Receipt · ${String(selected['invoice_number'] ?? selected['sale_number'] ?? '')}` : 'Recent shift sales'}
      subtitle={
        selected
          ? `${formatTime(selected['created_at'])} · ${money(Number(selected['total']) || 0)}`
          : `${String(session['register_name'] ?? 'Register')} · ${filtered.length} sales this shift`
      }
      footer={
        selected ? (
          <>
            <Btn
              size="sm"
              variant="quiet"
              icon={<ArrowLeftIcon className="size-3.5" />}
              onClick={() => setSelected(null)}
            >
              All shift sales
            </Btn>
            {onStartReturn && String(selected['status'] ?? '') !== 'voided' && (
              <Btn
                size="sm"
                variant="primary"
                icon={<RotateCcwIcon className="size-3.5" />}
                onClick={() => {
                  const sid = String(selected.id ?? '');
                  onClose();
                  if (sid) onStartReturn(sid);
                }}
              >
                Return / Exchange
              </Btn>
            )}
          </>
        ) : (
          <Btn size="sm" variant="quiet" onClick={onClose}>
            Close
          </Btn>
        )
      }
    >
      {selected ? (
        <div className="flex flex-col gap-3">
          <div className="flex flex-wrap items-center gap-1.5 rounded-[var(--radius)] border border-edge bg-panel2/50 p-2">
            <Btn
              size="xs"
              variant="ghost"
              loading={sharingBusy}
              icon={<GiftIcon className="size-3.5" />}
              onClick={() => void openGiftReceipt(selected)}
            >
              Gift receipt (no prices)
            </Btn>
            <Btn
              size="xs"
              variant="ghost"
              loading={sharingBusy}
              icon={<CopyIcon className="size-3.5" />}
              onClick={() => void copyShare(selected)}
            >
              Copy text
            </Btn>
            <Btn
              size="xs"
              variant="ghost"
              loading={sharingBusy}
              icon={<MessageCircleIcon className="size-3.5" />}
              onClick={() => void openWhatsapp(selected)}
            >
              WhatsApp
            </Btn>
          </div>
          <PrintedReceipt saleId={String(selected.id ?? '')} />
        </div>
      ) : (
        <div className="flex flex-col gap-2.5">
          <div className="relative">
            <SearchIcon className="pointer-events-none absolute top-1/2 left-2.5 size-3.5 -translate-y-1/2 text-ink3" />
            <TextInput
              autoFocus
              placeholder="Filter by receipt #, customer, or tender…"
              aria-label="Filter recent shift sales"
              value={query}
              onChange={(e) => setQuery(e.target.value)}
              className="ps-8"
            />
          </div>

          {sales.loading ? (
            <Skeleton className="h-44 w-full" ariaLabel="Loading shift sales" />
          ) : filtered.length === 0 ? (
            <p className={cn(chromeText.xs, 'm-0 py-8 text-center text-ink3')}>
              {query.trim() ? `No shift sales match “${query}”.` : 'No sales completed on this shift yet.'}
            </p>
          ) : (
            <ul className="m-0 flex list-none flex-col gap-1.5 p-0">
              {filtered.map((sale) => {
                const sid = String(sale.id ?? '');
                const ref = String(sale['invoice_number'] ?? sale['sale_number'] ?? sid.slice(0, 8));
                const customer = String(sale['customer_name'] ?? '').trim() || 'Walk-in';
                const total = Number(sale['total']) || 0;
                const status = String(sale['status'] ?? 'completed');
                return (
                  <li key={sid}>
                    <button
                      type="button"
                      onClick={() => setSelected(sale)}
                      className={cn(
                        focusRing,
                        'flex w-full items-center justify-between gap-2.5 rounded-[var(--radius)] border border-edge bg-panel px-3 py-2 text-start transition-colors hover:border-[var(--eh-line)] hover:bg-[var(--eh-soft)]/30',
                      )}
                    >
                      <div className="min-w-0 flex-1">
                        <div className="flex items-center gap-2">
                          <span className={cn(chromeText.xs, 'font-mono font-semibold text-ink')}>
                            {ref}
                          </span>
                          <StatusChip value={status} options={[saleStatusOption(status)]} />
                        </div>
                        <p className={cn(chromeText.xs, 'm-0 mt-0.5 truncate text-ink3')}>
                          {customer} · {formatTime(sale['created_at'])}
                          {sale['payment_method'] ? ` · ${String(sale['payment_method'])}` : ''}
                        </p>
                      </div>
                      <strong className={cn(chromeText.sm, 'erp-num shrink-0 text-ink')}>
                        {money(total)}
                      </strong>
                    </button>
                  </li>
                );
              })}
            </ul>
          )}
        </div>
      )}
    </Sheet>
  );
}
