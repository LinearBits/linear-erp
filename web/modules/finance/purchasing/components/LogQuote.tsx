import { useEffect, useId, useRef, useState, type FormEvent } from 'react';
import { PlusIcon } from 'lucide-react';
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
import { localIsoDay } from '@erp/kit/days';
import { formatMoney, formatQuantity } from '@erp/kit/format';
import { createEntity } from '@erp-platform/api/client';
import { ErpFormError, focusFirstInvalid } from '@erp/components/ErpFormError';
import { useFocusRescue } from '@erp/components/focusRescue';
import { ErpGrid, ErpSection, ErpStack } from '@erp/components/PageKit';
import { useUnsavedChanges } from '@erp/components/UnsavedChanges';
import { errorText } from '../lib/format';
import { quotationItems, type RfqLine } from '../lib/quoteCompare';
import { refreshPurchasing } from '../lib/refresh';

/** The quote form's fold key and its in-page anchor. */
export const LOG_QUOTE_SECTION = 'log-a-quote';
export const LOG_QUOTE_ANCHOR = 'log-quote';

/**
 * Enter the quote an invited supplier sent back: a unit price for every line.
 * A line left without a price is marked on the line itself; the browser asks
 * before a tab with a quote half typed is closed.
 */
export function LogQuote({
  rfqId,
  lines,
  suppliers,
  supplierLabel,
  lineLabel,
  currency,
}: {
  readonly rfqId: string;
  readonly lines: readonly RfqLine[];
  readonly suppliers: readonly string[];
  readonly supplierLabel: (id: string) => string;
  readonly lineLabel: (line: RfqLine) => string;
  readonly currency: string | undefined;
}) {
  const toast = useToast();
  const errorId = useId();
  const formRef = useRef<HTMLElement>(null);
  const doneRef = useRef<HTMLParagraphElement>(null);
  useFocusRescue(formRef, { fallback: doneRef });
  const [supplier, setSupplier] = useState('');
  const [prices, setPrices] = useState<Record<string, string>>({});
  const [lead, setLead] = useState('');
  const [validUntil, setValidUntil] = useState('');
  const [number, setNumber] = useState('');
  const [saving, setSaving] = useState(false);
  const [missing, setMissing] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);
  // Someone else can log the chosen supplier's quote while prices are typed:
  // those prices are not the next supplier's, so none is chosen for them.
  const taken = supplier !== '' && !suppliers.includes(supplier);
  const chosen = taken ? '' : supplier || (suppliers[0] ?? '');
  const total = lines.reduce((s, l) => s + (Number(prices[l.key]) || 0) * l.quantity, 0);
  const dirty =
    Object.values(prices).some((price) => price.trim() !== '') ||
    lead.trim() !== '' ||
    validUntil !== '' ||
    number.trim() !== '';
  useUnsavedChanges(dirty && suppliers.length > 0);

  useEffect(() => {
    if (missing) focusFirstInvalid(formRef.current);
  }, [missing]);

  if (suppliers.length === 0) {
    return (
      <p
        ref={doneRef}
        tabIndex={-1}
        className={cn(chromeText.xs, focusRing, 'm-0 rounded-sm text-ink3')}
      >
        Every supplier asked has quoted. Add suppliers on the RFQ record to ask more.
      </p>
    );
  }

  const submit = async (event: FormEvent) => {
    event.preventDefault();
    if (saving || !chosen) return;
    const built = quotationItems(lines, prices);
    if ('missing' in built) {
      if (built.missing === missing) focusFirstInvalid(formRef.current);
      else setMissing(built.missing);
      return;
    }
    setMissing(null);
    setSaving(true);
    setError(null);
    try {
      await createEntity('VendorQuotation', {
        rfq_id: rfqId,
        supplier_id: chosen,
        items: built.items,
        ...(lead.trim() ? { lead_time_days: Number(lead) } : {}),
        ...(validUntil ? { valid_until: validUntil } : {}),
        ...(number.trim() ? { quote_number: number.trim() } : {}),
      });
      refreshPurchasing();
      toast.push(`Quote from ${supplierLabel(chosen)} logged`, 'success');
      setPrices({});
      setLead('');
      setValidUntil('');
      setNumber('');
      setSupplier('');
    } catch (err) {
      setError(errorText(err, 'The quote was not saved.'));
    } finally {
      setSaving(false);
    }
  };

  return (
    <ErpSection
      data-print="hide"
      id={LOG_QUOTE_SECTION}
      domId={LOG_QUOTE_ANCHOR}
      landmark
      title="Log a quote"
      icon={PlusIcon}
      count={suppliers.length}
      description="Suppliers still to reply; enter the unit price they quoted for each line."
      padded
    >
      <ErpStack
        as="form"
        tight
        ref={formRef}
        onSubmit={(e) => void submit(e)}
        onChangeCapture={() => {
          if (!supplier) setSupplier(chosen);
        }}
      >
        <ErpGrid min="11rem" fit>
          <Field label="Supplier" required dense>
            <select
              className={INPUT_CLS}
              value={chosen}
              onChange={(e) => setSupplier(e.target.value)}
              required
            >
              {taken && (
                <option value="" disabled>
                  Choose a supplier
                </option>
              )}
              {suppliers.map((sid) => (
                <option key={sid} value={sid}>
                  {supplierLabel(sid)}
                </option>
              ))}
            </select>
          </Field>
          <Field label="Their quote number" dense>
            <TextInput
              placeholder="Q-20418"
              value={number}
              autoComplete="off"
              spellCheck={false}
              onChange={(e) => setNumber(e.target.value)}
            />
          </Field>
          <Field label="Lead time (days)" hint="From order to delivery." dense>
            <TextInput
              placeholder="14"
              type="number"
              min={0}
              step={1}
              inputMode="numeric"
              value={lead}
              onChange={(e) => setLead(e.target.value)}
            />
          </Field>
          <Field label="Valid until" dense>
            <TextInput
              type="date"
              value={validUntil}
              min={localIsoDay()}
              onChange={(e) => setValidUntil(e.target.value)}
            />
          </Field>
        </ErpGrid>
        <ul
          className="m-0 flex list-none flex-col divide-y divide-edge rounded-[var(--radius)] border border-edge p-0"
          aria-label="Unit prices"
        >
          {lines.map((line) => {
            const invalid = missing === line.key;
            return (
              <li
                key={line.key}
                className="flex flex-wrap items-center gap-2 px-[var(--erp-cell-x,0.625rem)] py-[var(--erp-cell-y,0.4rem)]"
              >
                <span className="min-w-0 flex-1">
                  <span className={cn(chromeText.sm, 'block truncate text-ink')}>
                    {lineLabel(line)}
                  </span>
                  <span className={cn(chromeText.xs, 'block text-ink3')}>
                    {`× ${formatQuantity(line.quantity)}`}
                  </span>
                </span>
                <span className="flex flex-col items-end gap-0.5">
                  <label className="flex items-center gap-1.5">
                    <span className={cn(chromeText.xs, 'text-ink3')}>Unit price</span>
                    <input
                      type="number"
                      min={0}
                      step="any"
                      inputMode="decimal"
                      aria-required="true"
                      aria-label={`Unit price of ${lineLabel(line)}`}
                      aria-invalid={invalid || undefined}
                      aria-describedby={invalid ? errorId : undefined}
                      className={cn(INPUT_CLS, 'w-28 text-end tabular-nums')}
                      value={prices[line.key] ?? ''}
                      onChange={(e) => {
                        setPrices((current) => ({ ...current, [line.key]: e.target.value }));
                        if (invalid) setMissing(null);
                      }}
                    />
                  </label>
                  {invalid && (
                    <span id={errorId} className={cn(chromeText.xs, 'text-bad')}>
                      Enter the unit price they quoted.
                    </span>
                  )}
                </span>
              </li>
            );
          })}
        </ul>
        {taken && !saving && (
          <ErpFormError>
            {`${supplierLabel(supplier)} already has a quote. Choose the supplier these prices came from.`}
          </ErpFormError>
        )}
        {error && <ErpFormError>{error}</ErpFormError>}
        <div className="flex flex-wrap items-center justify-end gap-2">
          <span className={cn(chromeText.sm, 'erp-num me-auto text-ink2')}>
            {`Total ${formatMoney(total, currency)}`}
          </span>
          <Btn
            variant="primary"
            type="submit"
            className="min-h-8"
            loading={saving}
            icon={<PlusIcon className="size-3.5" />}
          >
            Log quote
          </Btn>
        </div>
      </ErpStack>
    </ErpSection>
  );
}
