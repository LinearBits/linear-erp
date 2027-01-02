import { useId, useRef, useState, type FormEvent } from 'react';
import {
  Btn,
  Chip,
  chromeText,
  cn,
  DialogShortcutHint,
  Field,
  PillChoiceGroup,
  QuickFillChips,
  TextInput,
  useToast,
} from '@linearbits/sdk/ui';
import { callErpFunction } from '@erp-platform/api/client';
import { ErpStack } from '@erp/components/PageKit';
import { ButtonLink } from '@erp/components/ButtonLink';
import { CopyButton } from '@erp/components/CopyButton';
import { useAutomationAccess } from '@erp/components/automationAccess';
import { ruleStudioPath } from '@erp/components/automationIndex';
import { LogicFlowButton } from '@erp/components/LogicFlowButton';
import { RefPicker } from '@erp/components/RefPicker';
import { Sheet } from '@erp/components/Sheet';
import { errorText, formatPoints } from '../lib/loyaltyHub';

interface SimResult {
  readonly points_earned?: number | string;
  readonly points_rate?: number | string;
  readonly tier?: string;
  readonly multiplier?: number | string;
  readonly previous_balance?: number | string;
  readonly new_balance?: number | string;
}

const CHANNELS = [
  { value: 'pos', label: 'POS / In-store' },
  { value: 'invoice', label: 'Paid invoice' },
  { value: 'web', label: 'Online' },
  { value: 'wholesale', label: 'Wholesale' },
];

const finiteNum = (value: unknown, fallback = 0): number => {
  const n = Number(value);
  return Number.isFinite(n) ? n : fallback;
};

const earned = (result: SimResult) => {
  const points = finiteNum(result.points_earned);
  return `${formatPoints(points)} ${points === 1 ? 'pt' : 'pts'}`;
};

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
  const { editRules } = useAutomationAccess();
  const formId = useId();
  const [customerId, setCustomerId] = useState('');
  const [amount, setAmount] = useState('100');
  const [channel, setChannel] = useState('pos');
  const [busy, setBusy] = useState(false);
  const [result, setResult] = useState<SimResult | null>(null);
  const [comparison, setComparison] = useState<readonly (SimResult | null)[]>([]);
  const run = useRef(0);

  const forget = () => {
    run.current += 1;
    setBusy(false);
    setResult(null);
    setComparison([]);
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

  const ready = Boolean(customerId.trim()) && Number.isFinite(Number(amount)) && Number(amount) > 0;
  const quote = (source: string) =>
    callErpFunction<SimResult>('calculateLoyaltyPoints', {
      customer_id: customerId.trim(),
      amount,
      channel: source,
    });
  const calculate = async (event: FormEvent) => {
    event.preventDefault();
    if (busy || !ready) return;
    const ticket = ++run.current;
    setBusy(true);
    setComparison([]);
    setResult(null);
    try {
      const answer = await quote(channel);
      if (run.current === ticket) setResult(answer);
    } catch (err) {
      if (run.current === ticket) toast.push(errorText(err, 'Points calculation failed.'), 'error');
    } finally {
      if (run.current === ticket) setBusy(false);
    }
  };
  const compare = async () => {
    if (busy || !ready) return;
    const ticket = ++run.current;
    setBusy(true);
    const answers = await Promise.allSettled(CHANNELS.map((source) => quote(source.value)));
    if (run.current !== ticket) return;
    const next = answers.map((answer) => (answer.status === 'fulfilled' ? answer.value : null));
    setComparison(next);
    setResult(next[CHANNELS.findIndex((source) => source.value === channel)] ?? null);
    setBusy(false);
    const rejected = answers.find(
      (answer): answer is PromiseRejectedResult => answer.status === 'rejected',
    );
    if (rejected && next.every((item) => item === null)) {
      toast.push(errorText(rejected.reason, 'Points comparison failed.'), 'error');
    }
  };
  const channelLabel = CHANNELS.find((source) => source.value === channel)?.label;
  const balances =
    result?.previous_balance != null && result.new_balance != null
      ? `${formatPoints(Number(result.previous_balance))} → ${formatPoints(Number(result.new_balance))}`
      : '';

  return (
    <Sheet
      open={open}
      size="lg"
      onClose={close}
      title="Simulate loyalty points"
      subtitle="Preview points earned, active tier multiplier, and rate for a purchase."
      footer={
        <>
          <DialogShortcutHint label="to calculate" className="me-auto" />
          <Btn variant="ghost" onClick={close}>
            Close
          </Btn>
          <Btn variant="quiet" onClick={() => void compare()} disabled={busy || !ready}>
            Compare channels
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
        <div className="grid gap-3">
          <Field
            label="Purchase amount"
            required
            hint="Eligible amount after discounts, before tax."
            quickFill={
              <QuickFillChips
                label="Amount presets"
                activeValue={amount}
                onPick={(value) => edit(setAmount)(value)}
                options={['50', '100', '250', '500'].map((val) => ({
                  label: val,
                  value: val,
                }))}
              />
            }
          >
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
          <div className="flex flex-col gap-1">
            <span
              id="points-sim-channel-label"
              className={cn(chromeText.xs, 'font-medium text-ink2')}
            >
              Channel
            </span>
            <PillChoiceGroup
              aria-labelledby="points-sim-channel-label"
              value={channel}
              onChange={(value) => edit(setChannel)(value)}
              showIndicator={false}
              options={CHANNELS.map((source) => ({
                value: source.value,
                label: source.label,
              }))}
            />
          </div>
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
              <p className="mt-1 text-2xl font-bold tabular-nums text-ink">{earned(result)}</p>
              <p className={cn(chromeText.xs, 'mt-1 text-ink3')}>
                Rate: {formatPoints(finiteNum(result.points_rate, 0))} pts/unit · Multiplier:{' '}
                {formatPoints(finiteNum(result.multiplier, 1))}×
              </p>
              {balances && (
                <p className={cn(chromeText.sm, 'mt-2 text-ink2')}>Projected balance: {balances}</p>
              )}
              <CopyButton
                text="Copy estimate"
                value={[
                  `Purchase: ${amount} · ${channelLabel}`,
                  `Estimated points: ${earned(result)}`,
                  balances && `Projected balance: ${balances}`,
                ]
                  .filter(Boolean)
                  .join('\n')}
              />
            </div>
          )}
          {comparison.length > 0 && (
            <dl aria-label="Channel comparison" className="mt-2 divide-y divide-border-default">
              {CHANNELS.map((source, index) => {
                const answer = comparison[index];
                return (
                  <div
                    key={source.value}
                    className={cn(chromeText.sm, 'flex justify-between gap-2 py-2')}
                  >
                    <dt>{source.label}</dt>
                    <dd className="erp-num">{answer ? earned(answer) : 'Unavailable'}</dd>
                  </div>
                );
              })}
            </dl>
          )}
        </div>
        {editRules && (
          <div className="flex flex-wrap items-center gap-2 border-t border-edge pt-2 text-xs">
            <LogicFlowButton
              target={{ kind: 'rule', id: 'loyalty.calculate', title: 'Loyalty earn rule' }}
            >
              Earn rule flow
            </LogicFlowButton>
            <LogicFlowButton
              target={{
                kind: 'rule',
                id: 'loyalty.validate_redemption',
                title: 'Loyalty redemption rule',
              }}
            >
              Redemption flow
            </LogicFlowButton>
            <ButtonLink size="xs" variant="quiet" to={ruleStudioPath('loyalty.calculate')}>
              Edit earn rule
            </ButtonLink>
            <ButtonLink
              size="xs"
              variant="quiet"
              to={ruleStudioPath('loyalty.validate_redemption')}
            >
              Edit redemption rule
            </ButtonLink>
          </div>
        )}
      </ErpStack>
    </Sheet>
  );
}
