import { useId, useRef, useState, type FormEvent } from 'react';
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
import { ErpDialog } from '@erp/components/ErpDialog';
import { RefPicker } from '@erp/components/RefPicker';
import { ruleStudioPath } from '@erp/components/automationIndex';
import { LogicFlowButton } from '@erp/components/LogicFlowButton';

const PROMOTION_REF: readonly ErpEntityField[] = [
  { key: 'promotion_id', label: 'Promotion', type: 'ref', refEntity: 'Promotion' },
];
const MAX_LINES = 20;
const firstLine = { id: 1, productId: '', qty: '1' };
type CartLine = typeof firstLine;

/** `applyPromotions` reply; its amounts are decimals, sent as strings. */
interface SimulationResult {
  readonly cart_total?: number | string;
  readonly final_total?: number | string;
  readonly total_discount?: number | string;
  readonly applied_promotions?: readonly {
    readonly promotion_name?: string;
    readonly discount?: number | string;
    readonly type?: string;
    readonly lines?: readonly { readonly index: number; readonly discount: string | number }[];
  }[];
  readonly left_out?: readonly {
    readonly promotion_id: string;
    readonly promotion_name: string;
    readonly reason: string;
  }[];
  readonly rejected?: Readonly<Record<string, string>>;
}

/**
 * Runs the promotion engine (`applyPromotions`) against a test cart:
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
  const [lines, setLines] = useState([firstLine]);
  const nextId = useRef(2);
  const updateLine = (id: number, patch: Partial<CartLine>) =>
    setLines((current) => current.map((line) => (line.id === id ? { ...line, ...patch } : line)));
  const [channel, setChannel] = useState<'pos' | 'web' | 'wholesale' | 'api'>('pos');
  const [coupon, setCoupon] = useState('');
  const [busy, setBusy] = useState(false);
  const [evaluated, setEvaluated] = useState<{
    readonly asked: string;
    readonly result: SimulationResult;
  } | null>(null);
  const formId = useId();
  const money = (value: number | string | undefined) => formatMoney(Number(value ?? 0), currency);
  // A result stands only for the cart it was evaluated on.
  const items = lines.map(({ productId, qty }) => ({
    product_id: productId,
    quantity: Number(qty),
  }));
  const canEvaluate = items.every(
    ({ product_id, quantity }) =>
      product_id !== '' && Number.isSafeInteger(quantity) && quantity > 0,
  );
  const coupons = [
    ...new Set(
      coupon
        .split(',')
        .map((code) => code.trim())
        .filter(Boolean),
    ),
  ];
  const cart = { customer_id: customerId || undefined, channel, items, coupons };
  const asked = JSON.stringify(cart);
  const result = evaluated?.asked === asked ? evaluated.result : null;
  const applied = result?.applied_promotions ?? [];
  const rejected = Object.entries(result?.rejected ?? {});
  const promotionNames = useRefLabels(
    PROMOTION_REF,
    rejected.map(([id]) => ({ promotion_id: id })),
  );
  const close = () => {
    if (busy) return;
    onClose();
    setEvaluated(null);
  };

  const evaluate = async (event: FormEvent) => {
    event.preventDefault();
    if (busy || !canEvaluate) return;
    setBusy(true);
    setEvaluated(null);
    try {
      const res = await callErpFunction<SimulationResult>('applyPromotions', cart);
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
    <ErpDialog
      open={open}
      size="xlarge"
      padded={false}
      onClose={close}
      title="Test promotions"
      subtitle="Test a basket at catalog prices. Select a customer to use their pricing."
      className="md:max-w-[min(66rem,calc(100vw-2rem))]"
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
        className="grid min-h-0 flex-1 grid-cols-1 divide-y divide-border-default md:grid-cols-2 md:divide-x md:divide-y-0 md:overflow-hidden"
      >
        <div className="flex min-w-0 flex-col gap-3 p-4 sm:p-5 md:overflow-y-auto">
          <Field label="Customer (optional)">
            <RefPicker
              entity="Customer"
              name="promo_customer"
              label="Customer"
              value={customerId}
              onChange={setCustomerId}
            />
          </Field>
          {lines.map((line, index) => (
            <div key={line.id} className="flex flex-wrap items-end gap-2">
              <Field
                label={lines.length === 1 ? 'Product' : `Product ${index + 1}`}
                required
                className="min-w-0 flex-1"
              >
                <RefPicker
                  entity="Product"
                  required
                  name={`promo_product_${line.id}`}
                  label={`Product ${index + 1}`}
                  value={line.productId}
                  onChange={(productId) => updateLine(line.id, { productId })}
                />
              </Field>
              <Field label="Quantity" required className="w-24">
                <TextInput
                  required
                  type="number"
                  inputMode="numeric"
                  min="1"
                  step="1"
                  value={line.qty}
                  onChange={(event) => updateLine(line.id, { qty: event.target.value })}
                />
              </Field>
              {lines.length > 1 && (
                <Btn
                  variant="quiet"
                  size="xs"
                  type="button"
                  aria-label={`Remove product ${index + 1}`}
                  onClick={() =>
                    setLines((current) => current.filter((item) => item.id !== line.id))
                  }
                >
                  Remove
                </Btn>
              )}
            </div>
          ))}
          <Btn
            type="button"
            variant="quiet"
            className="self-start"
            disabled={lines.length >= MAX_LINES}
            onClick={() => {
              const id = nextId.current++;
              setLines((current) => [...current, { ...firstLine, id }]);
            }}
          >
            Add product
          </Btn>
          <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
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
            <Field label="Coupon code (optional)" hint="Separate multiple codes with commas.">
              <TextInput
                value={coupon}
                onChange={(e) => setCoupon(e.target.value)}
                placeholder="e.g. SAVE20"
                autoComplete="off"
                spellCheck={false}
              />
            </Field>
          </div>
        </div>
        <div className="flex min-w-0 flex-col gap-3 bg-surface-75/40 p-4 sm:p-5 md:overflow-y-auto">
          <div role="status" className="flex-1">
            {result ? (
              <div className="flex flex-col gap-2 rounded-[var(--radius)] border border-edge bg-panel p-3.5">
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
                        className="flex flex-wrap items-center justify-between gap-2 text-ink2"
                      >
                        <span className="min-w-0 truncate">
                          {p.promotion_name || p.type || 'Rule'}
                        </span>
                        <span className="erp-num">−{money(p.discount)}</span>
                        {lines.length > 1 &&
                          p.lines?.map((share) => (
                            <span key={share.index} className="basis-full text-ink3">
                              Product {share.index + 1} · −{money(share.discount)}
                            </span>
                          ))}
                      </li>
                    ))}
                  </ul>
                ) : (
                  <p className={cn(chromeText.xs, 'text-ink3')}>No active promotions matched.</p>
                )}
                {(rejected.length > 0 || result.left_out?.length) && (
                  <div className="flex flex-col gap-1 border-t border-edge pt-2 text-xs text-ink2">
                    <span className="font-medium text-ink">Not applied</span>
                    {result.left_out?.map((promo) => (
                      <span key={promo.promotion_id}>
                        {promo.promotion_name || 'Promotion'} · {promo.reason}
                      </span>
                    ))}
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
              </div>
            ) : (
              <div className="flex h-full min-h-32 flex-col items-center justify-center rounded-[var(--radius)] border border-dashed border-edge px-4 py-8 text-center">
                <p className={cn(chromeText.sm, 'm-0 font-medium text-ink2')}>
                  Ready to evaluate
                </p>
                <p className={cn(chromeText.xs, 'mt-1 text-ink3')}>
                  Pick one or more products on the left, then click Evaluate cart to inspect applied
                  and rejected rules.
                </p>
              </div>
            )}
          </div>
          <div className="flex flex-wrap items-center gap-2 border-t border-edge pt-2.5 text-xs">
            <LogicFlowButton target={{ kind: 'rule', id: 'promotions.apply', title: 'Promotions apply policy' }}>
              Apply policy flow
            </LogicFlowButton>
            <LogicFlowButton
              target={{
                kind: 'rule',
                id: 'promotions.stack_policy',
                title: 'Promotions stack policy',
              }}
            >
              Stack policy flow
            </LogicFlowButton>
            <ButtonLink size="xs" variant="quiet" to={ruleStudioPath('promotions.apply')}>
              Edit apply policy
            </ButtonLink>
            <ButtonLink size="xs" variant="quiet" to={ruleStudioPath('promotions.stack_policy')}>
              Edit stack policy
            </ButtonLink>
          </div>
        </div>
      </form>
    </ErpDialog>
  );
}
