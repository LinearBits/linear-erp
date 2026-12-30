import { useState, type FormEvent } from 'react';
import { Link } from 'react-router-dom';
import { ArrowLeftRightIcon, ArrowRightLeftIcon, RefreshCwIcon } from 'lucide-react';
import {
  Btn,
  chromeText,
  cn,
  Field,
  focusRing,
  INPUT_CLS,
  TextInput,
  useToast,
} from '@linearbits/sdk/ui';
import { dayMediumLabel } from '@erp/kit/days';
import { countOf, formatMoney } from '@erp/kit/format';
import { callErpFunction } from '@erp-platform/api/client';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import { useReviewResource } from '@erp/components/useReviewResource';
import { ErpStack } from '@erp/components/PageKit';
import { rateOn, type RateRow } from '../lib/fxRates';
import { LEDGER_CACHES } from '../lib/ledgerCaches';
import { journalPath } from '../lib/links';
import { Notice } from './Notice';

export const rateFormat = new Intl.NumberFormat(undefined, { maximumFractionDigits: 6 });

interface Conversion {
  readonly converted?: number;
  readonly rate?: number;
}

interface Revaluation {
  readonly as_of?: string;
  readonly journal_id?: string;
  readonly items?: number;
  readonly gain_loss?: number;
  readonly already_posted?: boolean;
}

const REVALUATION_INVALIDATES = LEDGER_CACHES;

function CurrencySelect({
  label,
  value,
  currencies,
  onChange,
}: {
  readonly label: string;
  readonly value: string;
  readonly currencies: readonly string[];
  readonly onChange: (code: string) => void;
}) {
  return (
    <Field label={label} dense className="min-w-0 flex-1">
      <select
        className={cn(INPUT_CLS, 'erp-select')}
        value={value}
        onChange={(e) => onChange(e.target.value)}
      >
        {currencies.map((c) => (
          <option key={c} value={c}>
            {c}
          </option>
        ))}
      </select>
    </Field>
  );
}

/**
 * Converts an amount at the rate in force (`convertCurrency`), falling back
 * to the newest rate on the screen when the server cannot convert it.
 */
export function ConvertTool({
  rates,
  currencies,
  base,
  pair,
  today,
}: {
  readonly rates: readonly RateRow[];
  readonly currencies: readonly string[];
  readonly base: string | undefined;
  /** The pair on screen: its currencies are converted until the viewer picks others. */
  readonly pair: { readonly from: string; readonly to: string } | undefined;
  readonly today: string;
}) {
  const [amount, setAmount] = useState('100');
  const [from, setFrom] = useState('');
  const [to, setTo] = useState(() => base ?? '');
  const fromCode = from || pair?.from || currencies[0] || '';
  const toCode = to || base || pair?.to || '';
  const [query, setQuery] = useState<{ amount: number; from: string; to: string } | null>(null);
  const conversion = useReviewResource<Conversion>(
    query ? `fn:convertCurrency:${query.amount}:${query.from}:${query.to}` : null,
    (signal) =>
      callErpFunction<Conversion>(
        'convertCurrency',
        { amount: query?.amount, from: query?.from, to: query?.to },
        signal,
      ),
  );
  const failed = conversion.error || conversion.lastError;
  const local = query && failed ? rateOn(rates, query.from, query.to, today) : null;

  const convert = (event: FormEvent) => {
    event.preventDefault();
    const n = Number(amount.replace(/[\s,]/g, ''));
    if (!amount.trim() || !Number.isFinite(n) || n < 0 || !fromCode || !toCode) return;
    setQuery({ amount: n, from: fromCode, to: toCode });
  };

  return (
    <ErpStack as="form" tight onSubmit={convert}>
      <Field label="Amount" dense>
        <TextInput
          inputMode="decimal"
          autoComplete="off"
          value={amount}
          onChange={(e) => {
            setAmount(e.target.value);
            setQuery(null);
          }}
        />
      </Field>
      <div className="flex items-end gap-1.5">
        <CurrencySelect
          label="From"
          value={fromCode}
          currencies={currencies}
          onChange={(value) => {
            setFrom(value);
            setQuery(null);
          }}
        />
        <Btn
          size="sm"
          variant="quiet"
          aria-label="Swap the currencies"
          icon={<ArrowLeftRightIcon className="size-3.5" />}
          onClick={() => {
            setQuery(null);
            setFrom(toCode);
            setTo(fromCode);
          }}
        />
        <CurrencySelect
          label="To"
          value={toCode}
          currencies={currencies}
          onChange={(value) => {
            setTo(value);
            setQuery(null);
          }}
        />
      </div>
      <Btn
        type="submit"
        variant="primary"
        icon={<ArrowRightLeftIcon className="size-3.5" />}
        disabled={currencies.length === 0}
        loading={conversion.loading}
      >
        Convert
      </Btn>
      {query && (
        <div
          aria-live="polite"
          className={cn(
            chromeText.sm,
            'rounded-[var(--radius)] bg-[var(--eh-soft,var(--panel2))] px-2.5 py-2',
          )}
        >
          {conversion.loading ? (
            <span className="text-ink3">Converting…</span>
          ) : !failed && conversion.data && typeof conversion.data.converted === 'number' ? (
            <>
              <p className="text-[length:var(--fs-xl)] font-semibold tabular-nums text-ink">
                {formatMoney(conversion.data.converted, query.to)}
              </p>
              <p className={cn(chromeText.xs, 'text-ink3')}>
                {formatMoney(query.amount, query.from)} at 1 {query.from} ={' '}
                {rateFormat.format(Number(conversion.data.rate) || 0)} {query.to}
              </p>
            </>
          ) : local ? (
            <>
              <p className="text-[length:var(--fs-xl)] font-semibold tabular-nums text-ink">
                {formatMoney(query.amount * local.rate, query.to)}
              </p>
              <p className={cn(chromeText.xs, 'text-ink3')}>
                From the {local.inverse ? 'inverse of the ' : ''}rate dated{' '}
                {dayMediumLabel(local.date)}
                {failed ? ' (the server could not convert it)' : ''}.
              </p>
            </>
          ) : (
            <span className="text-bad">
              {failed ?? `No rate converts ${query.from} into ${query.to}.`}
            </span>
          )}
        </div>
      )}
    </ErpStack>
  );
}

/**
 * Books the unrealised exchange difference on open foreign-currency items at
 * a date (`revalueForeignCurrency`).
 */
export function RevalueTool({
  base,
  today,
}: {
  readonly base: string | undefined;
  readonly today: string;
}) {
  const toast = useToast();
  const [asOf, setAsOf] = useState(today);
  const [revaluing, setRevaluing] = useState(false);
  const [revaluation, setRevaluation] = useState<Revaluation | null>(null);
  const [error, setError] = useState<string | null>(null);

  const revalue = async () => {
    setRevaluing(true);
    setError(null);
    try {
      const result = await callErpFunction<Revaluation>('revalueForeignCurrency', { as_of: asOf });
      setRevaluation(result);
      for (const prefix of REVALUATION_INVALIDATES) invalidateErpResources(prefix);
      toast.push(
        result.already_posted ? 'Already revalued for that date' : 'Revaluation posted',
        'success',
      );
    } catch (err) {
      setError(
        err instanceof Error && err.message ? err.message : 'The revaluation was not posted.',
      );
    } finally {
      setRevaluing(false);
    }
  };

  return (
    <ErpStack tight>
      <p className={cn(chromeText.xs, 'text-ink3')}>
        Books the unrealized exchange difference on open foreign-currency invoices, bills, and
        unapplied payments at the rates in force on the date; it reverses the next day. Closing a
        period does this for its end.
      </p>
      <div className="flex flex-wrap items-end gap-2">
        <Field label="As of" dense className="w-40">
          <TextInput
            type="date"
            value={asOf}
            max={today}
            onChange={(e) => setAsOf(e.target.value)}
          />
        </Field>
        <Btn
          variant="ghost"
          icon={<RefreshCwIcon className="size-3.5" />}
          onClick={() => void revalue()}
          disabled={!asOf}
          loading={revaluing}
        >
          {revaluing ? 'Revaluing…' : 'Revalue'}
        </Btn>
      </div>
      {error && <Notice>{error}</Notice>}
      {revaluation && (
        <p role="status" className={cn(chromeText.sm, 'text-ink2')}>
          {revaluation.already_posted ? 'Already revalued: ' : ''}
          {countOf(revaluation.items ?? 0, 'open item')},{' '}
          {(revaluation.gain_loss ?? 0) >= 0 ? 'gain' : 'loss'} of{' '}
          {formatMoney(Math.abs(revaluation.gain_loss ?? 0), base)}.{' '}
          {revaluation.journal_id && (
            <Link
              to={journalPath(revaluation.journal_id)}
              className={cn(focusRing, 'rounded font-medium text-[var(--eh-ink)] hover:underline')}
            >
              The journal
            </Link>
          )}
        </p>
      )}
    </ErpStack>
  );
}
