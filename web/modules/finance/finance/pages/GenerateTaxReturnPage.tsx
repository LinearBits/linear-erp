import { useEffect, useId, useRef, useState, type FormEvent } from 'react';
import { useNavigate, useSearchParams } from 'react-router-dom';
import { FileSpreadsheetIcon } from 'lucide-react';
import { Btn, Field, useToast } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { isIsoDay } from '@erp/kit/days';
import type { ErpEntityField } from '@erp/kit/entity';
import { callErpFunction } from '@erp-platform/api/client';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import { FieldInput } from '@erp/components/EntityForm';
import { focusFirstInvalid } from '@erp/components/ErpFormError';
import { ErpPage, ErpPanel } from '@erp/components/ErpPage';
import { ErpStack, SplitView } from '@erp/components/PageKit';
import { useErpCan, useErpCompany, useErpCurrency } from '@erp/hooks/useErpSession';
import { countOf, formatMoney } from '@erp/kit/format';
import { companyDay, presetRange } from '../lib/periods';
import { num } from '../lib/statements';
import { dayDiff, TAX_RETURN_TYPES, taxReturnType } from '../lib/taxFiling';
import { Notice } from '../components/Notice';
import { TaxReturnPreview } from '../components/TaxReturnPreview';
import { WithholdingReturnPreview } from '../components/WithholdingReturnPreview';

const FIELDS: readonly ErpEntityField[] = [
  {
    key: 'report_type',
    label: 'Return',
    type: 'enum',
    required: true,
    options: TAX_RETURN_TYPES,
  },
  { key: 'period_start', label: 'From', type: 'date', required: true },
  { key: 'period_end', label: 'To', type: 'date', required: true },
  {
    key: 'due_date',
    label: 'Pay by',
    type: 'date',
    hint: 'The day your tax authority wants the return paid. Leave empty if you do not know it yet.',
  },
];

interface GeneratedReturn {
  readonly adjustment_output_tax?: number | string | undefined;
  readonly adjustment_input_tax?: number | string | undefined;
}

/**
 * Computes a tax return for a period from the ledger (`generateTaxReport`) and
 * saves it as a draft. Generating a period again refreshes its draft; a filed
 * return is never regenerated. Tax posted into periods already filed is added
 * to the return, so it is declared once.
 */
export default function GenerateTaxReturnPage() {
  const toast = useToast();
  const can = useErpCan();
  const currency = useErpCurrency();
  const today = companyDay(useErpCompany()?.timezone);
  const navigate = useNavigate();
  const errorId = useId();
  // `?type=&start=&end=` (from the tax compliance calendar) fills the form in.
  const [params] = useSearchParams();
  const [draft, setDraft] = useState<Readonly<Record<string, string>>>(() => {
    const { from: start, to: end } = presetRange('last-month', today);
    const from = params.get('start') ?? '';
    const to = params.get('end') ?? '';
    const linked = isIsoDay(from) && isIsoDay(to) && from <= to;
    return {
      report_type: taxReturnType(params.get('type')),
      period_start: linked ? from : start,
      period_end: linked ? to : end,
      due_date: '',
    };
  });
  const [error, setError] = useState<string | null>(null);
  const [rangeError, setRangeError] = useState<{
    readonly field: string;
    readonly message: string;
  } | null>(null);
  const [saving, setSaving] = useState(false);
  const submitting = useRef(false);
  const canGenerate = can('taxreport:create');
  const start = draft['period_start'] ?? '';
  const end = draft['period_end'] ?? '';
  const due = draft['due_date'] ?? '';
  const valid = isIsoDay(start) && isIsoDay(end) && start <= end;
  const pickRange = (preset: 'last-month' | 'last-quarter') => {
    const { from, to } = presetRange(preset, today);
    setRangeError(null);
    setError(null);
    setDraft((current) => ({
      ...current,
      period_start: from,
      period_end: to,
      due_date: due >= to ? due : '',
    }));
  };
  const formRef = useRef<HTMLFormElement>(null);
  const returnsPath = erpModulePath('finance', 'tax-returns');

  useEffect(() => {
    if (rangeError) focusFirstInvalid(formRef.current);
  }, [rangeError]);

  const submit = async (event: FormEvent) => {
    event.preventDefault();
    if (!canGenerate || submitting.current) return;
    if (!isIsoDay(start) || !isIsoDay(end)) {
      setRangeError({
        field: isIsoDay(start) ? 'period_end' : 'period_start',
        message: 'Choose a valid date.',
      });
      return;
    }
    if (start > end) {
      setRangeError({ field: 'period_end', message: 'The period starts after it ends.' });
      return;
    }
    if (due && !isIsoDay(due)) {
      setRangeError({ field: 'due_date', message: 'Choose a valid due date.' });
      return;
    }
    if (due && due < end) {
      setRangeError({ field: 'due_date', message: 'The due date is before the period ends.' });
      return;
    }
    submitting.current = true;
    setSaving(true);
    setError(null);
    setRangeError(null);
    try {
      const report = await callErpFunction<GeneratedReturn>('generateTaxReport', {
        report_type: draft['report_type'],
        period_start: start,
        period_end: end,
        ...(due ? { due_date: due } : {}),
      });
      invalidateErpResources('entity:TaxReport:');
      const adjusted = num(report?.adjustment_output_tax) - num(report?.adjustment_input_tax);
      toast.push(
        adjusted === 0
          ? 'Tax return generated as a draft'
          : `Tax return generated as a draft, with ${formatMoney(adjusted, currency)} from periods already filed`,
        'success',
      );
      void navigate(returnsPath);
    } catch (err) {
      setError(
        err instanceof Error && err.message ? err.message : 'Could not generate the return.',
      );
    } finally {
      submitting.current = false;
      setSaving(false);
    }
  };

  const form = (
    <ErpPanel className="max-w-[36rem]">
      <ErpStack
        as="form"
        tight
        ref={formRef}
        className="p-[var(--erp-panel-pad,0.75rem)]"
        onSubmit={(e) => void submit(e)}
        aria-describedby={error ? errorId : undefined}
      >
        {error && <Notice id={errorId}>{error}</Notice>}
        {!canGenerate && <Notice>You need permission to generate a return.</Notice>}
        <div className="flex flex-wrap gap-2">
          <Btn size="sm" variant="quiet" disabled={saving} onClick={() => pickRange('last-month')}>
            Last month
          </Btn>
          <Btn
            size="sm"
            variant="quiet"
            disabled={saving}
            onClick={() => pickRange('last-quarter')}
          >
            Last quarter
          </Btn>
        </div>
        {FIELDS.map((field) => (
          <Field
            key={field.key}
            label={field.label}
            required={field.required}
            hint={field.hint}
            error={field.key === rangeError?.field ? rangeError.message : undefined}
          >
            <FieldInput
              field={field}
              value={draft[field.key] ?? ''}
              onChange={(value) => {
                if (saving) return;
                setError(null);
                setRangeError(null);
                setDraft((d) => ({ ...d, [field.key]: String(value) }));
              }}
            />
          </Field>
        ))}
        <div className="flex flex-wrap items-center justify-between gap-2">
          <span className="text-ink3" role="status">
            {valid ? countOf(dayDiff(start, end) + 1, 'day') : ''}
          </span>
          {due && (
            <Btn
              variant="quiet"
              size="sm"
              disabled={saving}
              onClick={() => {
                setDraft((current) => ({ ...current, due_date: '' }));
                setRangeError(null);
                setError(null);
              }}
            >
              Clear due date
            </Btn>
          )}
        </div>
        <div className="flex justify-end gap-2 pt-1">
          <Btn variant="ghost" disabled={saving} onClick={() => void navigate(returnsPath)}>
            Cancel
          </Btn>
          <Btn variant="primary" type="submit" loading={saving} disabled={!canGenerate}>
            {saving ? 'Generating…' : 'Generate return'}
          </Btn>
        </div>
      </ErpStack>
    </ErpPanel>
  );

  return (
    <ErpPage
      size="default"
      icon={FileSpreadsheetIcon}
      eyebrow="Finance"
      title="Generate tax return"
      description="The tax of one period, worked out from the ledger and saved as a draft return: VAT or sales tax, or the tax you deducted from suppliers."
    >
      {can('taxreport:view') ? (
        <SplitView
          inspectorTitle="Preview"
          width="26rem"
          inspectorResetKeys={[draft['report_type'], draft['period_start'], draft['period_end']]}
          inspector={
            draft['report_type'] === 'withholding' ? (
              <WithholdingReturnPreview from={start} to={end} />
            ) : (
              <TaxReturnPreview from={start} to={end} />
            )
          }
        >
          {form}
        </SplitView>
      ) : (
        form
      )}
    </ErpPage>
  );
}
