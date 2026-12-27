import { useId, useState, type Ref } from 'react';
import { CalculatorIcon } from 'lucide-react';
import { chromeText, cn, Field, INPUT_CLS, Skeleton, TextInput } from '@linearbits/sdk/ui';
import { ButtonLink } from '@erp/components/ButtonLink';
import { ErpStack } from '@erp/components/PageKit';
import { ruleStudioPath } from '@erp/components/automationIndex';
import type { TaxCalculatorInputs } from '../hooks/useTaxCalculatorInputs';
import { formatPercent } from '../lib/format';
import { quoteTax, type TaxRuleRow, type ZoneCoverage } from '../lib/taxCoverage';

/** A typed net amount ("1,250.50" or "1.250,50" or "12,50"), or null when invalid. */
function netAmount(text: string): number | null {
  const cleaned = text.replace(/\s+/g, '');
  if (!cleaned) return null;
  let normalized = cleaned;
  const lastComma = cleaned.lastIndexOf(',');
  const lastDot = cleaned.lastIndexOf('.');
  if (lastComma > -1 && lastDot > -1) {
    normalized =
      lastComma > lastDot
        ? cleaned.replace(/\./g, '').replace(',', '.')
        : cleaned.replace(/,/g, '');
  } else if (lastComma > -1) {
    const afterComma = cleaned.length - lastComma - 1;
    normalized = afterComma === 3 ? cleaned.replace(/,/g, '') : cleaned.replace(',', '.');
  }
  const net = Number(normalized);
  return Number.isFinite(net) && net >= 0 ? net : null;
}

/**
 * The tax on a net amount in a zone for a tax category, rule by rule. A bad
 * amount is flagged once the field is left, not while a value such as "-" or
 * "." is still being typed, and the flag goes as soon as the amount is fixed.
 */
export function TaxCalculator({
  inputs,
  amountRef,
  zones,
  rules,
  categories,
  defaultZoneId,
  loading = false,
  decimals = 2,
  money,
}: {
  readonly inputs: TaxCalculatorInputs;
  readonly amountRef?: Ref<HTMLInputElement> | undefined;
  readonly zones: readonly ZoneCoverage[];
  readonly rules: readonly TaxRuleRow[];
  readonly categories: readonly string[];
  readonly defaultZoneId: string;
  /** The zones and rates are being read for the first time. */
  readonly loading?: boolean | undefined;
  /** The decimals of the currency the amounts are in. */
  readonly decimals?: number | undefined;
  readonly money: (value: number) => string;
}) {
  const categoryListId = useId();
  const { zoneId, setZoneId, category, setCategory, amount, setAmount } = inputs;
  const quoteZone = zones.some((z) => z.zone.id === zoneId)
    ? zoneId
    : defaultZoneId || zones[0]?.zone.id || '';
  const net = netAmount(amount);
  const [amountFlagged, setAmountFlagged] = useState(net === null);
  const quote =
    quoteZone && net !== null ? quoteTax(rules, quoteZone, category, net, decimals) : null;

  if (loading && zones.length === 0) {
    return (
      <ErpStack
        tight
        role="status"
        aria-label="Loading the tax setup"
        className="p-[var(--erp-panel-pad,0.75rem)]"
      >
        <Skeleton className="h-8 w-full" />
        <Skeleton className="h-8 w-full" />
        <Skeleton className="h-20 w-full" />
      </ErpStack>
    );
  }

  return (
    <ErpStack tight className="p-[var(--erp-panel-pad,0.75rem)]">
      <div className="grid grid-cols-2 gap-[var(--erp-gap,0.5rem)]">
        <Field label="Zone" dense className="col-span-2">
          <select
            className={cn(INPUT_CLS, 'erp-select')}
            value={quoteZone}
            onChange={(e) => setZoneId(e.target.value)}
          >
            {zones.map(({ zone }) => (
              <option key={zone.id} value={zone.id}>
                {zone.name}
                {zone.isDefault ? ' (default)' : ''}
              </option>
            ))}
          </select>
        </Field>
        <Field
          label="Net amount"
          dense
          error={amountFlagged && net === null ? 'Enter an amount of zero or more.' : undefined}
        >
          <TextInput
            placeholder="100.00"
            ref={amountRef}
            inputMode="decimal"
            autoComplete="off"
            value={amount}
            onChange={(e) => {
              setAmount(e.target.value);
              if (netAmount(e.target.value) !== null) setAmountFlagged(false);
            }}
            onBlur={(e) => setAmountFlagged(netAmount(e.currentTarget.value) === null)}
          />
        </Field>
        <Field label="Tax category" dense>
          <TextInput
            list={categoryListId}
            autoComplete="off"
            value={category}
            placeholder="None"
            onChange={(e) => setCategory(e.target.value)}
          />
          <datalist id={categoryListId}>
            {categories.map((c) => (
              <option key={c} value={c} />
            ))}
          </datalist>
        </Field>
      </div>
      {quote ? (
        <dl
          className={cn(
            chromeText.sm,
            'm-0 flex flex-col divide-y divide-edge rounded-[var(--radius)] border border-edge bg-panel2 px-3',
          )}
          aria-live="polite"
        >
          {quote.lines.map((line) => (
            <div
              key={line.rule.id}
              className="flex flex-wrap items-baseline justify-between gap-2 py-2"
            >
              <dt className="min-w-0 text-ink2 [overflow-wrap:anywhere]">
                {line.rule.name}
                {line.rule.compound && line.rate !== line.rule.rate
                  ? ` (${formatPercent(line.rate)} with compounding)`
                  : ''}
              </dt>
              <dd className="erp-num m-0 text-ink">{money(line.tax)}</dd>
            </div>
          ))}
          <div className="flex flex-wrap items-baseline justify-between gap-2 py-2 font-semibold">
            <dt className="text-ink">Tax at {formatPercent(quote.rate)}</dt>
            <dd className="erp-num m-0 text-ink">{money(quote.tax)}</dd>
          </div>
          <div className="flex flex-wrap items-baseline justify-between gap-2 py-2">
            <dt className="text-ink3">Total with tax</dt>
            <dd className="erp-num m-0 text-ink2">{money(quote.gross)}</dd>
          </div>
          <div className="flex items-center justify-between gap-2 py-2 text-xs">
            <span className="text-ink3">
              {zones.find((z) => z.zone.id === quoteZone)?.zone.isDefault === false
                ? 'Preview only — non-default zones need a tax rule override.'
                : 'Uses active tax zone rules. A tax policy of your own goes first.'}
            </span>
            <ButtonLink to={ruleStudioPath('tax.determine_rate')}>Tax policy</ButtonLink>
          </div>
        </dl>
      ) : zones.length === 0 ? (
        <p className={cn(chromeText.xs, 'text-ink3')}>
          <CalculatorIcon aria-hidden="true" className="me-1 inline size-3.5" />
          Add a zone to quote tax.
        </p>
      ) : null}
    </ErpStack>
  );
}
