import { useState } from 'react';
import { chromeText, cn, Field, TextInput } from '@linearbits/sdk/ui';
import type { ErpFieldOption } from '@erp/kit/entity';
import { formatPercent } from '@erp/kit/format';
import { StatusChip } from '@erp/components/CommerceBlocks';
import { describeRule, tierDiscount, type RulesDraft } from '../lib/promotionRules';

/**
 * The rule in plain words as it is being edited, and for spend tiers, the
 * discount a basket total of the viewer's choosing would get.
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
  const tiered = draft.type === 'tiered_discount';
  const spend = Number(probe);
  const result = probe && Number.isFinite(spend) ? tierDiscount(draft, spend) : null;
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
      {tiered && draft.tiers.length > 0 && (
        <>
          <Field label="Try a basket total" dense>
            <TextInput
              inputMode="decimal"
              value={probe}
              onChange={(e) => setProbe(e.target.value)}
              placeholder="750"
            />
          </Field>
          <p role="status" className={cn(chromeText.sm, 'text-[var(--eh-ink)] tabular-nums')}>
            {result === null
              ? ''
              : result.belowMinimum
                ? 'Below the minimum order: no discount'
                : result.pct > 0
                  ? `${formatPercent(result.pct, 2)} off${result.capped ? ', capped' : ''}: ${money(result.amount)}`
                  : 'Below the first tier: no discount'}
          </p>
        </>
      )}
    </div>
  );
}
