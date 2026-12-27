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
import { countOf, formatQuantity } from '@erp/kit/format';
import { callErpFunction } from '@erp-platform/api/client';
import { ErpStack } from '@erp/components/PageKit';
import { ButtonLink } from '@erp/components/ButtonLink';
import { ruleStudioPath } from '@erp/components/automationIndex';
import { RefPicker } from '@erp/components/RefPicker';
import { Sheet } from '@erp/components/Sheet';
import { errorText } from '../lib/loyaltyHub';

interface SimResult {
  readonly points_earned?: number | string;
  readonly points_rate?: number | string;
  readonly tier?: string;
  readonly multiplier?: number | string;
}

/**
 * Previews what a purchase would earn (`calculateLoyaltyPoints`): the points,
 * the customer's tier and its multiplier. The inputs stay between openings;
 * the answer is cleared on close or when an input changes, and an answer that
 * arrives after either is dropped, so the estimate always matches the inputs.
 */
export function PointsSimulatorSheet({
  open,
  onClose,
}: {
  readonly open: boolean;
  readonly onClose: () => void;
}) {
  const toast = useToast();
  const formId = useId();
  const [customerId, setCustomerId] = useState('');
  const [amount, setAmount] = useState('100');
  const [channel, setChannel] = useState('pos');
  const [busy, setBusy] = useState(false);
  const [result, setResult] = useState<SimResult | null>(null);
  const run = useRef(0);

  const forget = () => {
    run.current += 1;
    setResult(null);
  };
  const close = () => {
    forget();
    onClose();
  };
  const edit =
    <T,>(set: (value: T) => void) =>
    (value: T) => {
      forget();
      set(value);
    };

  const ready = Boolean(customerId) && Number(amount) > 0;
  const calculate = async (event: FormEvent) => {
    event.preventDefault();
    if (busy || !ready) return;
    const ticket = run.current;
    setBusy(true);
    try {
      const answer = await callErpFunction<SimResult>('calculateLoyaltyPoints', {
        customer_id: customerId,
        amount,
        channel,
      });
      if (run.current === ticket) setResult(answer);
    } catch (err) {
      toast.push(errorText(err, 'Points calculation failed.'), 'error');
    } finally {
      setBusy(false);
    }
  };

  return (
    <Sheet
      open={open}
      onClose={close}
      title="Simulate loyalty points"
      subtitle="Preview points earned, active tier multiplier, and rate for a purchase."
      footer={
        <>
          <Btn variant="ghost" onClick={close} disabled={busy}>
            Close
          </Btn>
          <Btn type="submit" form={formId} variant="primary" loading={busy} disabled={!ready}>
            Calculate points
          </Btn>
        </>
      }
    >
      <ErpStack as="form" id={formId} noValidate onSubmit={(event) => void calculate(event)}>
        <Field label="Customer" required>
          <RefPicker
            entity="Customer"
            name="sim_customer"
            label="Customer"
            value={customerId}
            onChange={edit(setCustomerId)}
          />
        </Field>
        <div className="grid grid-cols-2 gap-3">
          <Field label="Purchase amount" required>
            <TextInput
              placeholder="80.00"
              type="number"
              inputMode="decimal"
              min="0"
              step="0.01"
              value={amount}
              onChange={(e) => edit(setAmount)(e.target.value)}
            />
          </Field>
          <Field label="Channel">
            <select
              className={INPUT_CLS}
              value={channel}
              onChange={(e) => edit(setChannel)(e.target.value)}
            >
              <option value="pos">POS / In-store</option>
              <option value="invoice">Paid invoice</option>
              <option value="web">Online</option>
              <option value="wholesale">Wholesale</option>
            </select>
          </Field>
        </div>
        <div aria-live="polite">
          {result && (
            <div className="rounded-[var(--radius)] border border-edge bg-panel2 p-3">
              <div className="flex items-center justify-between gap-2">
                <span className={cn(chromeText.xs, 'text-ink3')}>Estimated points earned</span>
                {result.tier && (
                  <Chip tone="accent" icon={null}>
                    {result.tier}
                  </Chip>
                )}
              </div>
              <p className="mt-1 text-2xl font-bold tabular-nums text-ink">
                {countOf(Number(result.points_earned ?? 0), 'pt', 'pts')}
              </p>
              <p className={cn(chromeText.xs, 'mt-1 text-ink3')}>
                Rate: {formatQuantity(Number(result.points_rate ?? 0))} pts/unit · Multiplier:{' '}
                {formatQuantity(Number(result.multiplier ?? 1))}×
              </p>
            </div>
          )}
        </div>
        <div className="flex flex-wrap items-center gap-2 border-t border-edge pt-2 text-xs">
          <ButtonLink to={ruleStudioPath('loyalty.calculate')}>Edit earn rule</ButtonLink>
          <ButtonLink to={ruleStudioPath('loyalty.validate_redemption')}>
            Edit redemption rule
          </ButtonLink>
        </div>
      </ErpStack>
    </Sheet>
  );
}
