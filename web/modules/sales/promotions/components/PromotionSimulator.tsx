import { useId, useState, type FormEvent } from 'react';
import {
  Btn,
  Chip,
  chromeText,
  cn,
  Field,
  INPUT_CLS,
  TextInput,
  useToast,
} from '@linearbits/sdk/ui';
import type { ErpEntityField } from '@erp/kit/entity';
import { formatMoney } from '@erp/kit/format';
import { useRefLabels } from '@erp/hooks/useRefLabels';
import { callErpFunction } from '@erp-platform/api/client';
import { ButtonLink } from '@erp/components/ButtonLink';
import { RefPicker } from '@erp/components/RefPicker';
import { Sheet } from '@erp/components/Sheet';
import { ruleStudioPath } from '@erp/components/automationIndex';

const PROMOTION_REF: readonly ErpEntityField[] = [
  { key: 'promotion_id', label: 'Promotion', type: 'ref', refEntity: 'Promotion' },
];

/** `applyPromotions` reply; its amounts are decimals, sent as strings. */
interface SimulationResult {
  readonly cart_total?: number | string;
  readonly final_total?: number | string;
  readonly total_discount?: number | string;
  readonly applied_promotions?: readonly {
    readonly promotion_name?: string;
    readonly discount?: number | string;
    readonly type?: string;
  }[];
  readonly rejected?: Readonly<Record<string, string>>;
}

/**
 * Runs the promotion engine (`applyPromotions`) against a one-line test cart:
 * which active rules and coupon codes match, and what the cart comes to.
 * Enter in any box evaluates the cart; nothing is saved.
 */
export function PromotionSimulator({
  open,
  onClose,
  currency,
}: {
  readonly open: boolean;
  readonly onClose: () => void;
  readonly currency: string | undefined;
}) {
  const toast = useToast();
  const [customerId, setCustomerId] = useState('');
  const [productId, setProductId] = useState('');
  const [channel, setChannel] = useState<'pos' | 'web' | 'wholesale' | 'api'>('pos');
  const [qty, setQty] = useState('1');
  const [coupon, setCoupon] = useState('');
  const [busy, setBusy] = useState(false);
  const [evaluated, setEvaluated] = useState<{
    readonly asked: string;
    readonly result: SimulationResult;
  } | null>(null);
  const formId = useId();
  const money = (value: number | string | undefined) => formatMoney(Number(value ?? 0), currency);
  // A result stands only for the cart it was evaluated on.
  const quantity = Number(qty);
  const canEvaluate = productId !== '' && Number.isSafeInteger(quantity) && quantity > 0;
  const asked = [customerId, productId, channel, qty, coupon].join('\n');
  const result = evaluated?.asked === asked ? evaluated.result : null;
  const applied = result?.applied_promotions ?? [];
  const rejected = Object.entries(result?.rejected ?? {});
  const promotionNames = useRefLabels(
    PROMOTION_REF,
    rejected.map(([id]) => ({ promotion_id: id })),
  );
  const close = () => {
    onClose();
    setEvaluated(null);
  };

  const evaluate = async (event: FormEvent) => {
    event.preventDefault();
    if (busy || !canEvaluate) return;
    setBusy(true);
    try {
      const res = await callErpFunction<SimulationResult>('applyPromotions', {
        customer_id: customerId || undefined,
        channel,
        items: [{ product_id: productId, quantity }],
        coupons: coupon.trim() ? [coupon.trim()] : [],
      });
      setEvaluated({ asked, result: res });
    } catch (err) {
      toast.push(
        err instanceof Error ? err.message : 'Could not test the cart. Try again.',
        'error',
      );
    } finally {
      setBusy(false);
    }
  };

  return (
    <Sheet
      open={open}
      onClose={close}
      title="Test promotions"
      subtitle="Choose a product to test discounts at its catalog price. Select a customer to use their pricing."
      footer={
        <>
          <Btn variant="ghost" onClick={close} disabled={busy}>
            Close
          </Btn>
          <Btn type="submit" form={formId} variant="primary" disabled={!canEvaluate} loading={busy}>
            Evaluate cart
          </Btn>
        </>
      }
    >
      <form
        id={formId}
        aria-label="Test cart"
        onSubmit={(event) => void evaluate(event)}
        className="flex flex-col gap-3"
      >
        <Field label="Customer (optional)">
          <RefPicker
            entity="Customer"
            name="promo_customer"
            label="Customer"
            value={customerId}
            onChange={setCustomerId}
          />
        </Field>
        <Field label="Product" required>
          <RefPicker
            entity="Product"
            required
            name="promo_product"
            label="Product"
            value={productId}
            onChange={setProductId}
          />
        </Field>
        <Field label="Channel">
          <select
            className={cn(INPUT_CLS, 'erp-select')}
            value={channel}
            onChange={(e) => setChannel(e.target.value as 'pos' | 'web' | 'wholesale' | 'api')}
          >
            <option value="pos">Point of sale</option>
            <option value="web">Online store</option>
            <option value="wholesale">Wholesale</option>
            <option value="api">API</option>
          </select>
        </Field>
        <Field label="Quantity" required>
          <TextInput
            placeholder="3"
            required
            type="number"
            inputMode="numeric"
            min="1"
            step="1"
            value={qty}
            onChange={(e) => setQty(e.target.value)}
          />
        </Field>
        <Field label="Coupon code (optional)">
          <TextInput
            value={coupon}
            onChange={(e) => setCoupon(e.target.value)}
            placeholder="e.g. SAVE20"
            autoComplete="off"
            spellCheck={false}
          />
        </Field>
        <div role="status">
          {result && (
            <div className="flex flex-col gap-2 rounded-[var(--radius)] border border-edge bg-panel2 p-3">
              {rejected.length > 0 && (
                <div className="flex flex-col gap-1 border-t border-edge pt-2 text-xs text-ink2">
                  <span className="font-medium text-ink">Not applied</span>
                  {rejected.map(([promoId, reason]) => (
                    <span key={promoId}>
                      <span className="text-ink3">
                        {promotionNames.get(promoId) ?? 'Promotion'}
                      </span>
                      : {reason}
                    </span>
                  ))}
                </div>
              )}
              <div
                className={cn(
                  chromeText.xs,
                  'flex flex-wrap items-center justify-between gap-2 text-ink3',
                )}
              >
                <span className="tabular-nums">Cart total: {money(result.cart_total)}</span>
                <Chip tone="good" icon={null}>
                  Discount: {money(result.total_discount)}
                </Chip>
              </div>
              <p className="text-xl font-bold tabular-nums text-ink">
                Final: {money(result.final_total)}
              </p>
              {applied.length > 0 ? (
                <ul
                  aria-label="Promotions applied"
                  className={cn(chromeText.xs, 'flex flex-col gap-1 border-t border-edge pt-2')}
                >
                  {applied.map((p, index) => (
                    <li
                      key={`${p.promotion_name ?? p.type ?? 'rule'}-${index}`}
                      className="flex items-center justify-between gap-2 text-ink2"
                    >
                      <span className="min-w-0 truncate">
                        {p.promotion_name || p.type || 'Rule'}
                      </span>
                      <span className="erp-num">−{money(p.discount)}</span>
                    </li>
                  ))}
                </ul>
              ) : (
                <p className={cn(chromeText.xs, 'text-ink3')}>No active promotions matched.</p>
              )}
            </div>
          )}
        </div>
        <div className="flex flex-wrap items-center gap-2 border-t border-edge pt-2 text-xs">
          <ButtonLink to={ruleStudioPath('promotions.apply')}>Edit apply policy</ButtonLink>
          <ButtonLink to={ruleStudioPath('promotions.stack_policy')}>Edit stack policy</ButtonLink>
        </div>
      </form>
    </Sheet>
  );
}
