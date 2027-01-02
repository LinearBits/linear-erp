import { lazy, Suspense, useState } from 'react';
import {
  CreditCardIcon,
  MailIcon,
  PencilIcon,
  PhoneIcon,
  ReceiptTextIcon,
  RotateCcwIcon,
  ShoppingCartIcon,
  SparklesIcon,
  UserCheckIcon,
  WalletIcon,
} from 'lucide-react';
import { Btn, chromeText, cn, DialogStepTabs, Skeleton, useToast } from '@linearbits/sdk/ui';
import type { ErpRecord } from '@erp/kit/entity';
import { formatDateTime } from '@erp/kit/format';
import { getEntity, listEntities } from '@erp-platform/api/client';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { useErpCurrency } from '@erp/hooks/useErpSession';
import { Barcode } from '@erp/components/Barcode';
import { StatusChip } from '@erp/components/CommerceBlocks';
import { ErpDialog, ErpDialogCancel } from '@erp/components/ErpDialog';
import { RefPicker } from '@erp/components/RefPicker';
import { useEditableEntitySurface } from '@erp/components/registryContext';
import { errorText } from '../lib/errors';
import { POS_PRODUCT_FIELDS, POS_VARIANT_FIELDS } from '../lib/posCatalogReads';
import type { TillAccount } from '../lib/tillMethods';
import type { TillLoyalty } from './PaymentSheet';
import { ReceiptSheet, saleStatusOption } from './ReceiptSheet';
import type { ScannedItem } from './useScanToSale';

const LazyInlineEditSheet = lazy(() =>
  import('@erp/components/InlineEditSheet').then((m) => ({ default: m.InlineEditSheet })),
);

/**
 * Customer 360 Quick-Lookup & 1-Tap Reorder Dialog (`F2`):
 * inspect customer contact, loyalty balance, store credit, account credit,
 * recent orders & returns, and reorder a past basket straight into the cart.
 */
export function Customer360Dialog({
  open,
  customerId,
  loyalty,
  storeCreditBalance,
  account,
  money,
  onSelectCustomer,
  onReorderItems,
  onClose,
}: {
  readonly open: boolean;
  readonly customerId: string;
  readonly loyalty: TillLoyalty | null;
  readonly storeCreditBalance: number;
  readonly account: TillAccount | null;
  readonly money: (n: number) => string;
  readonly onSelectCustomer: (id: string) => void;
  readonly onReorderItems: (items: readonly ScannedItem[]) => void;
  readonly onClose: () => void;
}) {
  const toast = useToast();
  const currency = useErpCurrency();
  const editableCustomer = useEditableEntitySurface('Customer');
  const [tab, setTab] = useState<'sales' | 'returns'>('sales');
  const [reorderingId, setReorderingId] = useState<string | null>(null);
  const [editing, setEditing] = useState(false);
  const [previewSaleId, setPreviewSaleId] = useState<string | null>(null);

  const customer = useErpResource(
    open && customerId ? `pos:c360:customer:${customerId}` : null,
    (signal) => getEntity('Customer', customerId, signal),
  );
  const recentSales = useErpResource(
    open && customerId ? `pos:c360:sales:${customerId}` : null,
    (signal) =>
      listEntities('Sale', {
        filter: { customer_id: customerId },
        sort: '-created_at',
        size: 15,
        fields: [
          'id',
          'invoice_number',
          'sale_number',
          'total',
          'status',
          'payment_method',
          'created_at',
          'items',
        ],
        signal,
      }),
  );
  const recentReturns = useErpResource(
    open && customerId && tab === 'returns' ? `pos:c360:returns:${customerId}` : null,
    (signal) =>
      listEntities('Return', {
        filter: { customer_id: customerId },
        sort: '-created_at',
        size: 10,
        fields: ['id', 'return_number', 'refund_amount', 'total', 'status', 'reason', 'created_at'],
        signal,
      }),
  );

  const reorderSale = async (sale: ErpRecord) => {
    const saleId = String(sale.id ?? '');
    if (!saleId || reorderingId) return;
    setReorderingId(saleId);
    try {
      const rawItems = Array.isArray(sale['items'])
        ? (sale['items'] as Record<string, unknown>[])
        : (
            await listEntities('SaleItem', {
              filter: { sale_id: saleId },
              size: 50,
              fields: ['id', 'product_id', 'variant_id', 'quantity', 'product_name'],
            })
          ).items;
      const productIds = Array.from(
        new Set(
          rawItems
            .map((r) => String(r['product_id'] ?? ''))
            .filter((id) => id !== '' && !id.startsWith('SYS-')),
        ),
      );
      if (productIds.length === 0) {
        toast.push('No reorderable catalog items found on that sale.', 'info');
        return;
      }
      const variantIds = Array.from(
        new Set(rawItems.map((r) => String(r['variant_id'] ?? '')).filter(Boolean)),
      );
      const [prodRes, varRes] = await Promise.all([
        listEntities('Product', {
          filter: { id: { $in: productIds }, is_active: true },
          size: productIds.length,
          fields: POS_PRODUCT_FIELDS,
        }),
        variantIds.length > 0
          ? listEntities('ProductVariant', {
              filter: { id: { $in: variantIds }, is_active: true },
              size: variantIds.length,
              fields: POS_VARIANT_FIELDS,
            })
          : Promise.resolve({ items: [] as ErpRecord[] }),
      ]);
      const prodById = new Map(prodRes.items.map((p) => [String(p.id), p]));
      const varById = new Map(varRes.items.map((v) => [String(v.id), v]));
      const picked: ScannedItem[] = [];
      for (const row of rawItems) {
        const pid = String(row['product_id'] ?? '');
        const vid = String(row['variant_id'] ?? '');
        const product = prodById.get(pid);
        if (!product) continue;
        const qty = Number(row['quantity']);
        picked.push({
          product,
          variant: vid ? (varById.get(vid) ?? null) : null,
          quantity: Number.isFinite(qty) && qty > 0 ? qty : 1,
        });
      }
      if (picked.length === 0) {
        toast.push('Items from that sale are no longer active in the catalog.', 'warn');
        return;
      }
      onReorderItems(picked);
      toast.push(`Added ${picked.length} item${picked.length === 1 ? '' : 's'} to cart`, 'success');
      onClose();
    } catch (err) {
      toast.push(errorText(err, 'Could not load items from that sale.'), 'warn');
    } finally {
      setReorderingId(null);
    }
  };

  const c = customer.data;
  const fullName =
    String(c?.['name'] ?? c?.['full_name'] ?? '').trim() ||
    [c?.['first_name'], c?.['last_name']].filter(Boolean).join(' ').trim() ||
    'Customer';
  const phone = String(c?.['phone'] ?? c?.['mobile'] ?? '').trim();
  const email = String(c?.['email'] ?? '').trim();
  const customerBarcode = String(c?.['barcode'] ?? c?.['customer_number'] ?? '').trim();
  const accountBalance = Number(c?.['account_balance'] ?? account?.owes ?? 0) || 0;
  const loyaltyValue = loyalty && loyalty.rate > 0 ? loyalty.points * loyalty.rate : 0;

  return (
    <ErpDialog
      open={open}
      onClose={onClose}
      size="large"
      hue="emerald"
      title="Customer 360"
      subtitle={
        customerId
          ? 'Profile, balances, order history & 1-tap reorder'
          : 'Pick a customer to attach & inspect'
      }
      leading={
        <span className="grid size-8 place-items-center rounded-[var(--radius)] bg-[var(--eh-soft)] text-[var(--eh-ink)]">
          <UserCheckIcon className="size-4" aria-hidden="true" />
        </span>
      }
      footer={
        <>
          {customerId && (
            <Btn
              size="sm"
              variant="quiet"
              onClick={() => {
                onSelectCustomer('');
              }}
            >
              Detach customer
            </Btn>
          )}
          <ErpDialogCancel>Close</ErpDialogCancel>
        </>
      }
    >
      <div className="flex flex-col gap-3">
        <div className="rounded-[var(--radius)] border border-edge bg-panel2/40 p-2.5">
          <RefPicker
            entity="Customer"
            label="Customer on this sale"
            name="c360_customer"
            value={customerId}
            placeholder="Search customer by name, phone, or email…"
            onChange={onSelectCustomer}
          />
        </div>

        {!customerId ? (
          <p
            className={cn(
              chromeText.xs,
              'm-0 rounded-[var(--radius)] border border-dashed border-edge bg-panel2/20 py-6 text-center text-ink3',
            )}
          >
            Choose a customer above to see their loyalty points, store credit, recent baskets, and
            1-tap reorder.
          </p>
        ) : (
          <>
            <div className="pos-elev-1 flex flex-wrap items-center justify-between gap-3 rounded-[var(--radius)] border border-edge bg-panel px-3 py-2.5">
              <div className="min-w-0 flex-1">
                <div className="flex flex-wrap items-center gap-2">
                  <p className={cn(chromeText.sm, 'm-0 font-semibold text-ink')}>
                    <bdi dir="auto">{fullName}</bdi>
                  </p>
                  {Boolean(c?.['tax_exempt']) && (
                    <span
                      className={cn(
                        chromeText.xs,
                        'rounded-full bg-[var(--eh-soft)] px-2 py-0.5 font-medium text-[var(--eh-ink)]',
                      )}
                    >
                      Tax-exempt
                    </span>
                  )}
                  {editableCustomer && (
                    <Btn
                      size="xs"
                      variant="ghost"
                      icon={<PencilIcon className="size-3" />}
                      onClick={() => setEditing(true)}
                    >
                      Edit
                    </Btn>
                  )}
                </div>
                <div className="mt-0.5 flex flex-wrap items-center gap-x-3 gap-y-0.5">
                  {phone && (
                    <span className={cn(chromeText.xs, 'inline-flex items-center gap-1 text-ink3')}>
                      <PhoneIcon className="size-3" /> {phone}
                    </span>
                  )}
                  {email && (
                    <span className={cn(chromeText.xs, 'inline-flex items-center gap-1 text-ink3')}>
                      <MailIcon className="size-3" /> {email}
                    </span>
                  )}
                </div>
              </div>
              {customerBarcode && (
                <Barcode value={customerBarcode} showText height={34} className="h-8 max-w-44" />
              )}
            </div>

            <div className="grid grid-cols-1 gap-2 sm:grid-cols-3">
              <div className="pos-elev-1 rounded-[var(--radius)] border border-edge bg-panel p-2.5">
                <p className={cn(chromeText.xs, 'm-0 inline-flex items-center gap-1 text-ink3')}>
                  <SparklesIcon className="size-3" /> Loyalty
                </p>
                <p className={cn(chromeText.title, 'm-0 mt-0.5 tabular-nums text-ink')}>
                  {loyalty ? `${loyalty.points.toLocaleString()} pts` : '0 pts'}
                </p>
                <p className={cn(chromeText.xs, 'm-0 text-ink3')}>
                  {loyalty?.tier || 'Standard'}
                  {loyaltyValue > 0 ? ` · Worth ${money(loyaltyValue)}` : ''}
                </p>
              </div>
              <div className="pos-elev-1 rounded-[var(--radius)] border border-edge bg-panel p-2.5">
                <p className={cn(chromeText.xs, 'm-0 inline-flex items-center gap-1 text-ink3')}>
                  <WalletIcon className="size-3" /> Store credit
                </p>
                <p
                  className={cn(
                    chromeText.title,
                    'm-0 mt-0.5 tabular-nums',
                    storeCreditBalance > 0 ? 'pos-money--credit' : 'text-ink',
                  )}
                >
                  {money(storeCreditBalance)}
                </p>
                <p className={cn(chromeText.xs, 'm-0 text-ink3')}>Ready at checkout</p>
              </div>
              <div className="pos-elev-1 rounded-[var(--radius)] border border-edge bg-panel p-2.5">
                <p className={cn(chromeText.xs, 'm-0 inline-flex items-center gap-1 text-ink3')}>
                  <CreditCardIcon className="size-3" /> Account balance
                </p>
                <p
                  className={cn(
                    chromeText.title,
                    'm-0 mt-0.5 tabular-nums',
                    accountBalance > 0.005
                      ? 'pos-money--due'
                      : accountBalance < -0.005
                        ? 'pos-money--credit'
                        : 'text-ink',
                  )}
                >
                  {accountBalance > 0.005
                    ? `Owes ${money(accountBalance)}`
                    : accountBalance < -0.005
                      ? `Credit ${money(Math.abs(accountBalance))}`
                      : money(0)}
                </p>
                <p className={cn(chromeText.xs, 'm-0 text-ink3')}>
                  {account
                    ? account.left !== null
                      ? `Available limit ${money(account.left)}`
                      : 'Open credit'
                    : 'Credit not enabled'}
                </p>
              </div>
            </div>

            <DialogStepTabs
              aria-label="Customer history"
              value={tab}
              onChange={(v) => setTab(v as 'sales' | 'returns')}
              items={[
                { id: 'sales', label: `Recent sales (${recentSales.data?.items.length ?? 0})` },
                { id: 'returns', label: 'Recent returns' },
              ]}
            />

            {tab === 'sales' ? (
              recentSales.loading ? (
                <Skeleton className="h-36 w-full" ariaLabel="Loading recent sales" />
              ) : (recentSales.data?.items ?? []).length === 0 ? (
                <p className={cn(chromeText.xs, 'm-0 py-4 text-center text-ink3')}>
                  No previous sales for this customer yet.
                </p>
              ) : (
                <ul className="pos-scroll m-0 flex max-h-60 list-none flex-col gap-1.5 overflow-y-auto p-0">
                  {(recentSales.data?.items ?? []).map((sale) => {
                    const sid = String(sale.id ?? '');
                    const ref = String(
                      sale['invoice_number'] ?? sale['sale_number'] ?? sid.slice(0, 8),
                    );
                    const total = Number(sale['total']) || 0;
                    return (
                      <li
                        key={sid}
                        className="flex flex-wrap items-center justify-between gap-2 rounded-[var(--radius)] border border-edge bg-panel px-3 py-2"
                      >
                        <div className="min-w-0">
                          <div className="flex items-center gap-2">
                            <span className={cn(chromeText.xs, 'font-mono font-semibold text-ink')}>
                              {ref}
                            </span>
                            <StatusChip option={saleStatusOption(sale['status'])} />
                          </div>
                          <p className={cn(chromeText.xs, 'm-0 mt-0.5 text-ink3')}>
                            {formatDateTime(sale['created_at'])}
                            {sale['payment_method'] ? ` · ${String(sale['payment_method'])}` : ''}
                          </p>
                        </div>
                        <div className="flex items-center gap-1.5">
                          <strong className={cn(chromeText.sm, 'pos-money--price erp-num')}>
                            {money(total)}
                          </strong>
                          <Btn
                            size="xs"
                            variant="quiet"
                            title="Preview & print receipt"
                            aria-label={`Preview receipt ${ref}`}
                            icon={<ReceiptTextIcon className="size-3" />}
                            onClick={() => setPreviewSaleId(sid)}
                          >
                            Receipt
                          </Btn>
                          <Btn
                            size="xs"
                            variant="ghost"
                            loading={reorderingId === sid}
                            icon={<ShoppingCartIcon className="size-3" />}
                            onClick={() => void reorderSale(sale)}
                          >
                            Reorder
                          </Btn>
                        </div>
                      </li>
                    );
                  })}
                </ul>
              )
            ) : recentReturns.loading ? (
              <Skeleton className="h-32 w-full" ariaLabel="Loading recent returns" />
            ) : (recentReturns.data?.items ?? []).length === 0 ? (
              <p className={cn(chromeText.xs, 'm-0 py-4 text-center text-ink3')}>
                No past returns for this customer.
              </p>
            ) : (
              <ul className="pos-scroll m-0 flex max-h-60 list-none flex-col gap-1.5 overflow-y-auto p-0">
                {(recentReturns.data?.items ?? []).map((ret) => {
                  const rid = String(ret.id ?? '');
                  const amount = Number(ret['refund_amount'] ?? ret['total']) || 0;
                  return (
                    <li
                      key={rid}
                      className="flex items-center justify-between gap-2 rounded-[var(--radius)] border border-edge bg-panel px-3 py-2"
                    >
                      <div className="min-w-0">
                        <div className="flex items-center gap-2">
                          <RotateCcwIcon className="size-3 text-ink3" aria-hidden="true" />
                          <span className={cn(chromeText.xs, 'font-mono font-semibold text-ink')}>
                            {String(ret['return_number'] ?? rid.slice(0, 8))}
                          </span>
                          <StatusChip
                            option={{
                              value: String(ret['status'] ?? 'completed'),
                              label: String(ret['status'] ?? 'Completed'),
                              tone: 'accent',
                            }}
                          />
                        </div>
                        <p className={cn(chromeText.xs, 'm-0 mt-0.5 text-ink3')}>
                          {formatDateTime(ret['created_at'])}
                          {ret['reason'] ? ` · ${String(ret['reason'])}` : ''}
                        </p>
                      </div>
                      <strong className={cn(chromeText.sm, 'erp-num text-ink')}>
                        {money(amount)}
                      </strong>
                    </li>
                  );
                })}
              </ul>
            )}
          </>
        )}
      </div>
      {editing && customerId && editableCustomer && (
        <Suspense
          fallback={
            <span role="status" className="sr-only">
              Loading editor…
            </span>
          }
        >
          <LazyInlineEditSheet
            open={editing}
            surface={editableCustomer.surface}
            recordId={customerId}
            onClose={() => setEditing(false)}
            onUpdated={() => customer.reload()}
          />
        </Suspense>
      )}
      {previewSaleId && (
        <ReceiptSheet
          saleId={previewSaleId}
          currency={currency}
          onClose={() => setPreviewSaleId(null)}
        />
      )}
    </ErpDialog>
  );
}
