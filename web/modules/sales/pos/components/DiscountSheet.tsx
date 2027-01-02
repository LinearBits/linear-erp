import { useId, useState } from 'react';
import { Trash2Icon } from 'lucide-react';
import { Btn, chromeText, cn, DialogShortcutHint, Field, TextInput } from '@linearbits/sdk/ui';
import type { ErpRecord } from '@erp/kit/entity';
import { formatMoney } from '@erp/kit/format';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { useErpRole } from '@erp/hooks/useErpSession';
import { ErpDialog } from '@erp/components/ErpDialog';
import { LogicFlowInlineLink } from '@erp/components/LogicFlowButton';
import { Segments } from '@erp/components/Segments';
import { useUnsavedChanges } from '@erp/components/UnsavedChanges';
import { parseAmount, roundMoney } from '../lib/checkout';
import { cartTotals, type CartDiscount, type CartLine, type LineDiscount } from '../lib/cart';
import { evaluateDiscountApproval, evaluateOverringPolicy } from '../lib/posPolicies';
import { PercentChips, ReasonField } from './DiscountParts';
import { ManagerApproval } from './ManagerApproval';
import { useFieldErrors } from './focusHelpers';
import type { LineEdit } from './OrderLine';

type Mode = 'none' | 'percent' | 'amount' | 'price';

function initialValue(discount: LineDiscount | CartDiscount | null | undefined): string {
  return discount ? String(discount.value) : '';
}

type DiscountField = 'quantity' | 'value' | 'reason';

const VALUE_LABEL: Readonly<Record<Exclude<Mode, 'none'>, string>> = {
  percent: 'Percent off',
  amount: 'Amount off the line',
  price: 'New unit price',
};

function readValue(mode: Mode, text: string, decimals: number): number | null {
  if (mode === 'none') return 0;
  if (mode === 'percent') {
    const n = parseAmount(text, 2);
    return n !== null && n > 0 && n <= 100 ? n : null;
  }
  return parseAmount(text, decimals);
}

/**
 * Edits one cart line: quantity, a discount (percent, amount off, or a price
 * override down from the catalog price), the reason, and a line note.
 * Checkout caps a cashier's discount and asks for a manager above the cap.
 */
export function LineSheet({
  line,
  unitPrice,
  session,
  currency,
  decimals,
  pricesIncludeTax,
  edit,
  askRemoval = false,
  onApply,
  onRemove,
  onClose,
}: {
  readonly line: CartLine;
  readonly unitPrice: number | undefined;
  readonly session?: ErpRecord | null | undefined;
  readonly currency: string;
  readonly decimals: number;
  readonly pricesIncludeTax: boolean;
  /** What the sheet was opened to change: it starts there. */
  readonly edit?: LineEdit | undefined;
  /** The line is being taken off and policy wants a manager for it. */
  readonly askRemoval?: boolean | undefined;
  readonly onApply: (line: CartLine) => void;
  readonly onRemove: () => void;
  readonly onClose: () => void;
}) {
  const money = (n: number) => formatMoney(n, currency || undefined);
  const role = useErpRole();
  const [quantity, setQuantity] = useState(String(line.quantity));
  const startMode: Mode = line.discount?.kind ?? (edit === 'discount' ? 'percent' : 'none');
  const [mode, setMode] = useState<Mode>(startMode);
  const [value, setValue] = useState(initialValue(line.discount));
  const [reason, setReason] = useState(line.discount?.reason ?? '');
  const [note, setNote] = useState(line.note ?? '');
  const [needRemoveApproval, setNeedRemoveApproval] = useState(askRemoval);
  /** Remove was pressed while the overring policy had not answered: the next press is knowing. */
  const [unchecked, setUnchecked] = useState(false);
  const fields = useFieldErrors<DiscountField>();
  const formId = useId();
  const { guard, prompt } = useUnsavedChanges(
    quantity !== String(line.quantity) ||
      mode !== startMode ||
      value !== initialValue(line.discount) ||
      reason !== (line.discount?.reason ?? '') ||
      note !== (line.note ?? ''),
  );
  const leave = () => guard(onClose);

  const qty = parseAmount(quantity, 3);
  const amount = readValue(mode, value, decimals);
  const discount: LineDiscount | null =
    mode === 'none' || amount === null ? null : { kind: mode, value: amount, reason };
  const preview =
    unitPrice !== undefined && qty !== null && qty > 0
      ? cartTotals([{ quantity: qty, unitPrice, taxRate: 0, discount }], null, {
          decimals,
          pricesIncludeTax,
        }).lines[0]
      : undefined;
  const overringAmount = preview?.gross ?? (unitPrice ?? 0) * line.quantity;
  const overringPolicy = useErpResource(
    overringAmount > 0 ? `pos:overring-policy:${overringAmount}:${role ?? ''}` : null,
    (signal) =>
      evaluateOverringPolicy(
        {
          amount: overringAmount,
          cashierRole: role ?? 'cashier',
          operation: 'void',
        },
        signal,
      ),
  );
  const removalUnknown = overringAmount > 0 && !line.giftCard && !overringPolicy.data;

  const apply = () => {
    if (qty === null || qty <= 0) return fields.fail('quantity', 'Enter a quantity above zero.');
    if (mode !== 'none' && amount === null) {
      return fields.fail(
        'value',
        mode === 'percent' ? 'Enter a percent between 0 and 100.' : 'Enter the amount.',
      );
    }
    if (
      mode === 'price' &&
      unitPrice !== undefined &&
      amount !== null &&
      amount > roundMoney(unitPrice, decimals)
    ) {
      return fields.fail('value', `A till cannot charge more than the price, ${money(unitPrice)}.`);
    }
    if (mode !== 'none' && !reason.trim())
      return fields.fail('reason', 'Say why the price changes.');
    fields.clear();
    onApply({
      ...line,
      quantity: qty,
      discount: mode === 'none' ? null : discount,
      note: note.trim() || undefined,
    });
  };

  return (
    <ErpDialog
      open
      size="medium"
      hue="emerald"
      onClose={leave}
      title={line.name}
      subtitle={
        unitPrice !== undefined
          ? `${money(unitPrice)} ${line.unit ? `per ${line.unit}` : 'each'}`
          : 'Pricing…'
      }
      footer={
        <>
          <DialogShortcutHint label="to apply" className="me-auto" />
          <Btn
            variant="danger"
            icon={<Trash2Icon className="size-3.5" />}
            onClick={() => {
              if (overringPolicy.data?.requiresManagerPin && session) {
                setNeedRemoveApproval(true);
                return;
              }
              if (removalUnknown && !unchecked) {
                setUnchecked(true);
                return;
              }
              onRemove();
            }}
          >
            {removalUnknown && unchecked ? 'Remove anyway' : 'Remove line'}
          </Btn>
          <Btn variant="quiet" onClick={leave}>
            Cancel
          </Btn>
          <Btn variant="primary" type="submit" form={formId}>
            Apply
          </Btn>
        </>
      }
    >
      <form
        ref={fields.formRef}
        id={formId}
        noValidate
        className="flex flex-col gap-3"
        onSubmit={(e) => {
          e.preventDefault();
          apply();
        }}
      >
        <Field
          label={line.unit ? `Quantity (${line.unit})` : 'Quantity'}
          required
          error={fields.errorOf('quantity')}
        >
          <TextInput
            inputMode="decimal"
            autoComplete="off"
            value={quantity}
            onChange={(e) => setQuantity(e.target.value)}
          />
        </Field>
        <Segments<Mode>
          label="Discount"
          value={mode}
          onChange={(next) => {
            setMode(next);
            setValue(
              next === 'price' && unitPrice !== undefined
                ? String(roundMoney(unitPrice, decimals))
                : '',
            );
          }}
          options={[
            { value: 'none', label: 'No discount' },
            { value: 'percent', label: '% off' },
            { value: 'amount', label: 'Amount off' },
            { value: 'price', label: 'New price' },
          ]}
        />
        {mode !== 'none' && (
          <>
            <Field label={VALUE_LABEL[mode]} required error={fields.errorOf('value')}>
              <TextInput
                inputMode="decimal"
                autoComplete="off"
                value={value}
                autoFocus
                onChange={(e) => setValue(e.target.value)}
              />
            </Field>
            {mode === 'percent' && <PercentChips value={value} onPick={setValue} />}
            <ReasonField value={reason} error={fields.errorOf('reason')} onChange={setReason} />
          </>
        )}
        <Field label="Line note" hint="Gift wrap, special order…">
          <TextInput
            placeholder="Small scratch on the back"
            value={note}
            autoFocus={edit === 'note'}
            onChange={(e) => setNote(e.target.value)}
          />
        </Field>
        {preview && (
          <dl
            className={cn(
              chromeText.sm,
              'grid grid-cols-[1fr_auto] gap-x-4 gap-y-1 border-t border-edge pt-3',
            )}
          >
            <dt className="text-ink3">Line</dt>
            <dd className="erp-num m-0 text-ink">{money(preview.gross)}</dd>
            <dt className="text-ink3">Discount</dt>
            <dd className="erp-num m-0 text-ink">
              {preview.lineDiscount > 0 ? `−${money(preview.lineDiscount)}` : '—'}
            </dd>
            <dt className="font-semibold text-ink">Line after discount</dt>
            <dd className="erp-num m-0 font-semibold text-ink">
              {money(roundMoney(preview.gross - preview.lineDiscount, decimals))}
            </dd>
          </dl>
        )}
        {overringPolicy.data?.requiresManagerPin && (
          <p className={cn(chromeText.xs, 'flex flex-wrap items-center gap-x-2 gap-y-1 text-warn')}>
            <span>
              {overringPolicy.data.rejectionReason ||
                'Overring policy: removing or voiding this line amount requires a manager approval.'}
            </span>
            <LogicFlowInlineLink
              target={{
                kind: 'rule',
                id: overringPolicy.data.rule?.key || 'pos.overring.policy',
                title: overringPolicy.data.rule?.title || 'Overring policy',
              }}
            >
              View rule flow
            </LogicFlowInlineLink>
          </p>
        )}
        {removalUnknown && unchecked && (
          <p role="alert" className={cn(chromeText.xs, 'text-warn')}>
            Could not check whether removing {line.name} needs a manager. Press Remove anyway to
            take it off.
          </p>
        )}
      </form>
      {needRemoveApproval && session && (
        <ManagerApproval
          need={{
            action: 'void_sale',
            resourceId: String(session.id ?? ''),
            amount: overringAmount,
            message:
              overringPolicy.data?.rejectionReason ||
              `Removing ${line.name} (${money(overringAmount)}) requires manager approval.`,
            rule: overringPolicy.data?.rule ?? null,
            refused: false,
            discountPct: null,
            tokenField: 'approval_token',
            title: 'Approve removing line',
          }}
          session={session}
          reason={`Remove cart line: ${line.name}`}
          money={money}
          onApproved={() => {
            setNeedRemoveApproval(false);
            onRemove();
          }}
        />
      )}
      {prompt}
    </ErpDialog>
  );
}

/** A discount on the whole cart, spread over its lines by value. */
export function CartDiscountSheet({
  discount,
  left,
  currency,
  decimals,
  onApply,
  onClose,
}: {
  readonly discount: CartDiscount | null;
  /** What the lines come to after their own discounts. */
  readonly left: number;
  readonly currency: string;
  readonly decimals: number;
  readonly onApply: (discount: CartDiscount | null) => void;
  readonly onClose: () => void;
}) {
  const money = (n: number) => formatMoney(n, currency || undefined);
  const role = useErpRole();
  const [mode, setMode] = useState<Exclude<Mode, 'price'>>(discount?.kind ?? 'percent');
  const [value, setValue] = useState(initialValue(discount));
  const [reason, setReason] = useState(discount?.reason ?? '');
  const fields = useFieldErrors<DiscountField>();
  const formId = useId();
  const { guard, prompt } = useUnsavedChanges(
    mode !== (discount?.kind ?? 'percent') ||
      value !== initialValue(discount) ||
      reason !== (discount?.reason ?? ''),
  );
  const leave = () => guard(onClose);
  const amount = readValue(mode, value, decimals);
  const off =
    amount === null
      ? null
      : mode === 'percent'
        ? roundMoney((left * amount) / 100, decimals)
        : Math.min(left, amount);
  const discountPct =
    off !== null && left > 0
      ? roundMoney((off / left) * 100, 2)
      : mode === 'percent'
        ? (amount ?? 0)
        : 0;
  const discountPolicy = useErpResource(
    mode !== 'none' && discountPct > 0 && left > 0
      ? `pos:discount-policy:${discountPct}:${left}:${role ?? ''}`
      : null,
    (signal) =>
      evaluateDiscountApproval({ discountPct, role: role ?? 'cashier', saleTotal: left }, signal),
  );

  const apply = () => {
    if (mode === 'none') return onApply(null);
    if (amount === null || amount <= 0) {
      return fields.fail(
        'value',
        mode === 'percent' ? 'Enter a percent between 0 and 100.' : 'Enter the amount.',
      );
    }
    if (!reason.trim()) return fields.fail('reason', 'Say why the cart is discounted.');
    fields.clear();
    onApply({ kind: mode, value: amount, reason: reason.trim() });
  };

  return (
    <ErpDialog
      open
      size="small"
      hue="emerald"
      onClose={leave}
      title="Cart discount"
      subtitle={`Lines come to ${money(left)}`}
      footer={
        <>
          <DialogShortcutHint label="to apply" className="me-auto" />
          {discount && (
            <Btn variant="danger" onClick={() => onApply(null)}>
              Remove discount
            </Btn>
          )}
          <Btn variant="quiet" onClick={leave}>
            Cancel
          </Btn>
          <Btn variant="primary" type="submit" form={formId}>
            Apply
          </Btn>
        </>
      }
    >
      <form
        ref={fields.formRef}
        id={formId}
        noValidate
        className="flex flex-col gap-3"
        onSubmit={(e) => {
          e.preventDefault();
          apply();
        }}
      >
        <Segments<Exclude<Mode, 'price'>>
          label="Discount"
          value={mode}
          onChange={(next) => {
            setMode(next);
            setValue('');
          }}
          options={[
            { value: 'percent', label: '% off' },
            { value: 'amount', label: 'Amount off' },
            { value: 'none', label: 'None' },
          ]}
        />
        {mode !== 'none' && (
          <>
            <Field
              label={mode === 'percent' ? 'Percent off' : 'Amount off'}
              required
              error={fields.errorOf('value')}
            >
              <TextInput
                inputMode="decimal"
                autoComplete="off"
                value={value}
                autoFocus
                onChange={(e) => setValue(e.target.value)}
              />
            </Field>
            {mode === 'percent' && <PercentChips value={value} onPick={setValue} />}
            <ReasonField value={reason} error={fields.errorOf('reason')} onChange={setReason} />
            {off !== null && off > 0 && (
              <p
                className={cn(
                  chromeText.sm,
                  'flex flex-wrap items-center gap-x-2 gap-y-1 tabular-nums text-ink2',
                )}
              >
                <span>
                  Takes {money(off)} off, spread over the lines by value.{' '}
                  {discountPolicy.data?.requiresManager
                    ? discountPolicy.data.rejectionReason ||
                      'Policy: this discount exceeds your role threshold and will require manager approval at checkout.'
                    : discountPolicy.data?.autoApprove
                      ? 'Policy: within your auto-approval threshold.'
                      : 'A discount over your limit needs a manager at checkout.'}
                </span>
                <LogicFlowInlineLink
                  target={{
                    kind: 'rule',
                    id: 'sales.discount_approval',
                    title: 'Discount approval rule',
                  }}
                >
                  View rule flow
                </LogicFlowInlineLink>
              </p>
            )}
          </>
        )}
      </form>
      {prompt}
    </ErpDialog>
  );
}
