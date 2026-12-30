import { useState } from 'react';
import { chromeText, cn, Field, TextInput } from '@linearbits/sdk/ui';
import type { ErpFieldOption } from '@erp/kit/entity';
import { StatusChip } from '@erp/components/CommerceBlocks';
import {
  describeRule,
  previewDiscount,
  rulesPayload,
  type RulesDraft,
} from '../lib/promotionRules';

/**
 * The rule in plain words as it is being edited, and the discount for an
 * eligible basket or one eligible line.
 */
export function RulePreview({
  draft,
  status,
  money,
}: {
  readonly draft: RulesDraft;
  readonly status: ErpFieldOption;
  readonly money: (value: number) => string;
}) {
  const [probe, setProbe] = useState('');
  const [eligibleText, setEligibleText] = useState('');
  const [quantity, setQuantity] = useState('');
  const line = draft.type === 'buy_x_get_y';
  const targeted = line || draft.appliesTo !== 'all';
  const spend = Number(probe);
  const eligible = targeted ? Number(eligibleText) : spend;
  const units = Number(quantity);
  const valid =
    Number.isFinite(spend) &&
    spend >= 0 &&
    Number.isFinite(eligible) &&
    eligible >= 0 &&
    eligible <= spend &&
    (!line || (Number.isSafeInteger(units) && units > 0));
  const rule = rulesPayload(draft);
  const ready = probe.trim() && (!targeted || eligibleText.trim()) && (!line || quantity.trim());
  const result = ready && valid && rule.ok ? previewDiscount(draft, spend, eligible, units) : null;
  return (
    <div className="flex flex-col gap-2 p-[var(--erp-panel-pad,0.75rem)]">
      <StatusChip option={status} />
      <ul aria-label="The rule in words" className="flex flex-col gap-1">
        {describeRule(draft, money).map((line, index) => (
          <li key={`${index}-${line}`} className={cn(chromeText.sm, 'text-ink')}>
            {line}
          </li>
        ))}
      </ul>
      <Field label="Try a basket total" dense>
        <TextInput
          type="number"
          min={0}
          step="any"
          inputMode="decimal"
          value={probe}
          onChange={(e) => setProbe(e.target.value)}
          placeholder="750"
        />
      </Field>
      {targeted && (
        <Field label={line ? 'Eligible line total' : 'Eligible spend'} dense>
          <TextInput
            type="number"
            min={0}
            step="any"
            inputMode="decimal"
            value={eligibleText}
            onChange={(e) => setEligibleText(e.target.value)}
          />
        </Field>
      )}
      {line && (
        <Field label="Units on that line" dense>
          <TextInput
            type="number"
            min={1}
            step={1}
            inputMode="numeric"
            value={quantity}
            onChange={(e) => setQuantity(e.target.value)}
          />
        </Field>
      )}
      {!rule.ok && <p className={cn(chromeText.xs, 'text-warn')}>{rule.error}</p>}
      {ready && !valid && (
        <p className={cn(chromeText.xs, 'text-warn')}>
          Use non-negative totals, with eligible spend no greater than the basket. Enter whole units
          for a line.
        </p>
      )}
      {result && (
        <p role="status" className={cn(chromeText.sm, 'text-[var(--eh-ink)] tabular-nums')}>
          {result.belowMinimum
            ? 'Below the minimum order: no discount'
            : `${line ? `${result.freeUnits} free · ` : ''}${money(result.amount)} off${result.capped ? ' (capped)' : ''} · ${money(spend - result.amount)} after discount`}
        </p>
      )}
      <p className={cn(chromeText.xs, 'text-ink3')}>
        Assumes eligible customers and items, before other promotions.
      </p>
    </div>
  );
}
