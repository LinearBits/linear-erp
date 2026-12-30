import { useState } from 'react';
import { Btn, chromeText, cn, Field, TextInput } from '@linearbits/sdk/ui';
import { ErpPanel } from '@erp/components/ErpPage';
import { useFieldShown } from '@erp/hooks/useRoleView';
import type { ErpRecord } from '@erp/kit/entity';
import { currencyMinorUnits, formatMoney } from '@erp/kit/format';
import { marginPercent, num } from '@erp/kit/supplyStock';
import { formatMargin } from '../lib/product';
import { DetailRow } from './ProductDetailParts';

export function PriceScenario({
  product,
  currency,
}: {
  readonly product: ErpRecord;
  readonly currency: string | undefined;
}) {
  const shown = useFieldShown();
  const [draft, setDraft] = useState('');
  const [target, setTarget] = useState('');
  const current = num(product['price']);
  const cost = shown('product', 'cost_price') ? num(product['cost_price']) : 0;
  const floor = shown('product', 'min_price') ? num(product['min_price']) : 0;
  const proposed = draft === '' ? current : Number(draft);
  const valid = Number.isFinite(proposed) && proposed >= 0;
  const margin = marginPercent(proposed, cost);
  const fraction = 10 ** currencyMinorUnits(currency);
  const goal = Number(target);
  const validGoal = target !== '' && goal >= 0 && goal < 100;
  const needed = validGoal ? Math.ceil((cost * fraction * 100) / (100 - goal)) / fraction : 0;
  if (!shown('product', 'price')) return null;
  return (
    <ErpPanel title="Try a price" description="Preview only. No prices are saved." padded>
      <div className="flex flex-col gap-2">
        <Field label="Proposed price" error={valid ? undefined : 'Enter a non-negative price.'}>
          <TextInput
            type="number"
            min={0}
            step={1 / fraction}
            inputMode="decimal"
            value={draft}
            placeholder={String(current)}
            onChange={(e) => setDraft(e.target.value)}
          />
        </Field>
        {cost > 0 && (
          <div className="flex items-end gap-2">
            <Field
              label="Target margin (%)"
              className="flex-1"
              error={target && !validGoal ? 'Use 0 to less than 100%.' : undefined}
            >
              <TextInput
                type="number"
                min={0}
                max={99.99}
                step="0.01"
                value={target}
                inputMode="decimal"
                onChange={(e) => setTarget(e.target.value)}
              />
            </Field>
            <Btn
              variant="quiet"
              disabled={!validGoal || !Number.isFinite(needed)}
              onClick={() => setDraft(String(needed))}
            >
              Use target
            </Btn>
          </div>
        )}
        {valid && (
          <dl className="m-0 divide-y divide-edge tabular-nums" aria-live="polite">
            <DetailRow label="Price change">{formatMoney(proposed - current, currency)}</DetailRow>
            {cost > 0 && (
              <>
                <DetailRow label="Gross profit per unit">
                  {formatMoney(proposed - cost, currency)}
                </DetailRow>
                <DetailRow label="Gross margin">
                  {margin === null ? '—' : formatMargin(margin)}
                </DetailRow>
              </>
            )}
          </dl>
        )}
        {valid && proposed < floor && (
          <p role="status" className={cn(chromeText.sm, 'text-warn')}>
            {`Below the minimum price of ${formatMoney(floor, currency)}.`}
          </p>
        )}
        {(draft || target) && (
          <Btn
            variant="quiet"
            onClick={() => {
              setDraft('');
              setTarget('');
            }}
          >
            Reset price
          </Btn>
        )}
      </div>
    </ErpPanel>
  );
}
