import { useId, useState, type FormEvent } from 'react';
import { Btn, Chip, chromeText, cn, Field, TextInput, useToast } from '@linearbits/sdk/ui';
import { callErpFunction } from '@erp-platform/api/client';
import { RefPicker } from '@erp/components/RefPicker';
import { Sheet } from '@erp/components/Sheet';
import { errorText } from '../lib/format';

/** The pricing engine's answer (`ResolvePriceResponse`); amounts are decimal strings. */
interface ResolvedPrice {
  readonly final_price?: number | string;
  readonly base_price?: number | string;
  readonly price_source?: string;
}

const PRICE_LIST_SOURCE = 'price_list:';

/** The list a price came from, or the rule that set it, in words. */
function sourceOf(source: string | undefined): { readonly chip: string; readonly list: string } {
  const raw = (source ?? '').trim();
  if (raw.startsWith(PRICE_LIST_SOURCE)) {
    return { chip: 'Price list', list: raw.slice(PRICE_LIST_SOURCE.length) };
  }
  return { chip: raw.replace(/_/g, ' '), list: '' };
}

/** Asks the pricing engine what one product costs on a price list. */
export function PriceSimulatorSheet({
  open,
  onClose,
  priceListId,
  money,
}: {
  readonly open: boolean;
  readonly onClose: () => void;
  readonly priceListId: string;
  readonly money: (value: number) => string;
}) {
  const toast = useToast();
  const [productId, setProductId] = useState('');
  const [customerId, setCustomerId] = useState('');
  const [qty, setQty] = useState('1');
  const [busy, setBusy] = useState(false);
  const [result, setResult] = useState<{
    readonly asked: string;
    readonly price: ResolvedPrice;
  } | null>(null);
  const formId = useId();
  const asked = [productId, customerId, qty].join('\n');
  const price = result?.asked === asked ? result.price : null;

  const close = () => {
    setResult(null);
    onClose();
  };

  const resolve = async (event: FormEvent) => {
    event.preventDefault();
    if (busy || !productId) return;
    setBusy(true);
    try {
      setResult({
        asked,
        price: await callErpFunction<ResolvedPrice>('resolvePrice', {
          product_id: productId,
          customer_id: customerId || undefined,
          active_price_list_id: priceListId,
          quantity: Math.max(1, Number(qty) || 1),
          channel: 'sales_order',
        }),
      });
    } catch (err) {
      toast.push(errorText(err, 'Price resolution failed.'), 'error');
    } finally {
      setBusy(false);
    }
  };

  return (
    <Sheet
      open={open}
      size="lg"
      onClose={close}
      title="Simulate resolved price"
      subtitle="Check the exact unit price resolved by the pricing engine for this price list."
      footer={
        <>
          <Btn variant="ghost" onClick={close} disabled={busy}>
            Close
          </Btn>
          <Btn type="submit" form={formId} variant="primary" disabled={!productId} loading={busy}>
            Resolve price
          </Btn>
        </>
      }
    >
      <form id={formId} onSubmit={(e) => void resolve(e)} className="flex flex-col gap-3">
        <Field label="Product" required>
          <RefPicker
            entity="Product"
            name="resolve_product"
            label="Product"
            value={productId}
            onChange={setProductId}
          />
        </Field>
        <Field label="Customer (optional)">
          <RefPicker
            entity="Customer"
            name="resolve_customer"
            label="Customer"
            value={customerId}
            onChange={setCustomerId}
          />
        </Field>
        <Field label="Quantity">
          <TextInput
            type="number"
            inputMode="numeric"
            min="1"
            step="1"
            value={qty}
            onChange={(e) => setQty(e.target.value)}
          />
        </Field>
      </form>
      <div role="status" className={cn(price && 'mt-3')}>
        {price && (
          <div className="rounded-[var(--radius)] border border-edge bg-panel2 p-[var(--erp-panel-pad,0.75rem)]">
            <div className="flex items-center justify-between gap-2">
              <span className={cn(chromeText.xs, 'text-ink3')}>Resolved unit price</span>
              {sourceOf(price.price_source).chip && (
                <Chip tone="accent" icon={null}>
                  {sourceOf(price.price_source).chip}
                </Chip>
              )}
            </div>
            <p className="mt-1 text-2xl font-bold text-ink tabular-nums">
              {money(Number(price.final_price ?? 0))}
            </p>
            <p className={cn(chromeText.xs, 'mt-1 text-ink3')}>
              Base price: {money(Number(price.base_price ?? 0))}
              {sourceOf(price.price_source).list
                ? ` · List: ${sourceOf(price.price_source).list}`
                : ''}
            </p>
          </div>
        )}
      </div>
    </Sheet>
  );
}
