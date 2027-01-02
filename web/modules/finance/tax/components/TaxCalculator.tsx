import { useId, useState, type Ref } from 'react';
import { CalculatorIcon } from 'lucide-react';
import { chromeText, cn, Field, INPUT_CLS, Skeleton, TextInput } from '@linearbits/sdk/ui';
import { ButtonLink } from '@erp/components/ButtonLink';
import { CopyButton } from '@erp/components/CopyButton';
import { ErpStack } from '@erp/components/PageKit';
import { Segments } from '@erp/components/Segments';
import { ruleStudioPath } from '@erp/components/automationIndex';
import { LogicFlowButton } from '@erp/components/LogicFlowButton';
import type { TaxCalculatorInputs } from '../hooks/useTaxCalculatorInputs';
import { formatPercent } from '../lib/format';
import { quoteTax, type TaxRuleRow, type ZoneCoverage } from '../lib/taxCoverage';

/** A typed amount ("1,250.50" or "1.250,50" or "12,50"), or null when invalid. */
function parseAmount(text: string, decimals: number): number | null {
  const cleaned = text.replace(/\s+/g, '');
  if (!/^[\d.,]+$/.test(cleaned)) return null;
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
    const grouped = afterComma === 3 && (decimals !== 3 || lastComma !== cleaned.indexOf(','));
    normalized = grouped ? cleaned.replace(/,/g, '') : cleaned.replace(',', '.');
  }
  const net = Number(normalized);
  return Number.isSafeInteger(Math.round(net * 10 ** decimals)) ? net : null;
}

/**
 * The tax on an amount in a zone for a tax category, rule by rule. A bad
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
  const {
    zoneId,
    setZoneId,
    category,
    setCategory,
    amount,
    setAmount,
    included,
    setIncluded,
    comparison,
    setComparison,
  } = inputs;
  const quoteZone = zones.some((z) => z.zone.id === zoneId)
    ? zoneId
    : defaultZoneId || zones[0]?.zone.id || '';
  const parsed = parseAmount(amount, decimals);
  const [amountFlagged, setAmountFlagged] = useState(parsed === null);
  const quote =
    quoteZone && parsed !== null
      ? quoteTax(rules, quoteZone, category, parsed, decimals, included)
      : null;
  const compared = zones.find(({ zone }) => zone.id === comparison && zone.id !== quoteZone);
  const second =
    compared && parsed !== null
      ? quoteTax(rules, compared.zone.id, category, parsed, decimals, included)
      : null;
  const activeZone = zones.find(({ zone }) => zone.id === quoteZone)?.zone;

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
      <Segments
        label="Price basis"
        value={included ? 'gross' : 'net'}
        options={[
          { value: 'net', label: 'Before tax' },
          { value: 'gross', label: 'Tax included' },
        ]}
        onChange={(value) => setIncluded(value === 'gross')}
      />
      <button
        tabIndex={0}
        type="button"
        className={cn(chromeText.xs, 'self-end cursor-pointer text-ink2 underline hover:text-ink')}
        onClick={() => {
          setZoneId('');
          setAmount('100');
          setCategory('');
          setIncluded(false);
          setComparison('');
          setAmountFlagged(false);
        }}
      >
        Reset calculator
      </button>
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
          label={included ? 'Amount including tax' : 'Net amount'}
          dense
          error={amountFlagged && parsed === null ? 'Enter an amount of zero or more.' : undefined}
        >
          <TextInput
            placeholder="100.00"
            ref={amountRef}
            inputMode="decimal"
            autoComplete="off"
            value={amount}
            onChange={(e) => {
              setAmount(e.target.value);
              if (parseAmount(e.target.value, decimals) !== null) setAmountFlagged(false);
            }}
            onBlur={(e) => setAmountFlagged(parseAmount(e.currentTarget.value, decimals) === null)}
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
        {zones.length > 1 && (
          <Field label="Compare with" dense className="col-span-2">
            <select
              className={cn(INPUT_CLS, 'erp-select')}
              value={compared?.zone.id ?? ''}
              onChange={(e) => setComparison(e.target.value)}
            >
              <option value="">No comparison</option>
              {zones
                .filter(({ zone }) => zone.id !== quoteZone)
                .map(({ zone }) => (
                  <option key={zone.id} value={zone.id}>
                    {zone.name}
                  </option>
                ))}
            </select>
          </Field>
        )}
      </div>
      {quote ? (
        <dl
          className={cn(
            chromeText.sm,
            'm-0 flex flex-col divide-y divide-edge rounded-[var(--radius)] border border-edge bg-panel2 px-3',
          )}
          aria-live="polite"
        >
          {included && (
            <div className="flex justify-between gap-2 py-2">
              <dt className="text-ink3">Before tax</dt>
              <dd className="erp-num m-0 text-ink">{money(quote.net)}</dd>
            </div>
          )}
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
          {second && compared && (
            <div className="flex flex-col gap-1 py-2">
              <dt className="font-medium text-ink">
                {compared.zone.name} · {formatPercent(second.rate)}
              </dt>
              <dd className="m-0 text-ink2">
                {money(second.tax)} tax · {money(included ? second.net : second.gross)}{' '}
                {included ? 'before tax' : 'total'}
              </dd>
            </div>
          )}
          <div className="flex flex-wrap items-center justify-between gap-2 py-2 text-xs">
            <span className="text-ink3">
              {activeZone?.isDefault === false
                ? 'Preview only — non-default zones need a tax rule override.'
                : 'Uses active tax zone rules. A tax policy of your own goes first.'}
            </span>
            <CopyButton
              label="Copy tax quote"
              text="Copy quote"
              value={[
                [activeZone?.name, category.trim()].filter(Boolean).join(' · '),
                `Before tax: ${money(quote.net)}`,
                ...quote.lines.map((line) => `${line.rule.name}: ${money(line.tax)}`),
                `Tax at ${formatPercent(quote.rate)}: ${money(quote.tax)}`,
                `Total with tax: ${money(quote.gross)}`,
              ].join('\n')}
            />
            <LogicFlowButton
              target={{ kind: 'rule', id: 'tax.determine_rate', title: 'Tax rate policy' }}
            >
              Tax policy flow
            </LogicFlowButton>
            <ButtonLink size="xs" variant="quiet" to={ruleStudioPath('tax.determine_rate')}>
              Tax policy
            </ButtonLink>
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
