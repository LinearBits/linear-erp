import { useEffect, useId, useRef, useState, type FormEvent } from 'react';
import { useNavigate, useSearchParams } from 'react-router-dom';
import { FileSpreadsheetIcon } from 'lucide-react';
import { Btn, Field, useToast } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { addDays, isIsoDay, localIsoDay, monthStart } from '@erp/kit/days';
import type { ErpEntityField } from '@erp/kit/entity';
import { callErpFunction } from '@erp-platform/api/client';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import { FieldInput } from '@erp/components/EntityForm';
import { focusFirstInvalid } from '@erp/components/ErpFormError';
import { ErpPage, ErpPanel } from '@erp/components/ErpPage';
import { ErpStack, SplitView } from '@erp/components/PageKit';
import { useErpCan } from '@erp/hooks/useErpSession';
import { Notice } from '../ui/Notice';
import { TaxReturnPreview } from '../ui/TaxReturnPreview';

const FIELDS: readonly ErpEntityField[] = [
  {
    key: 'report_type',
    label: 'Return',
    type: 'enum',
    required: true,
    options: [
      { value: 'vat_return', label: 'VAT return' },
      { value: 'sales_tax', label: 'Sales tax' },
    ],
  },
  { key: 'period_start', label: 'From', type: 'date', required: true },
  { key: 'period_end', label: 'To', type: 'date', required: true },
];

function lastMonth(): { readonly start: string; readonly end: string } {
  const end = addDays(monthStart(localIsoDay()), -1);
  return { start: monthStart(end), end };
}

/**
 * Computes a tax return for a period from the ledger (`generateTaxReport`) and
 * saves it as a draft. Generating a period again refreshes its draft; a filed
 * return is never regenerated.
 */
export default function GenerateTaxReturnPage() {
  const toast = useToast();
  const can = useErpCan();
  const navigate = useNavigate();
  const errorId = useId();
  // `?type=&start=&end=` (from the tax compliance calendar) fills the form in.
  const [params] = useSearchParams();
  const [draft, setDraft] = useState<Readonly<Record<string, string>>>(() => {
    const { start, end } = lastMonth();
    const type = params.get('type');
    const from = params.get('start') ?? '';
    const to = params.get('end') ?? '';
    const linked = isIsoDay(from) && isIsoDay(to) && from <= to;
    return {
      report_type: type === 'sales_tax' ? 'sales_tax' : 'vat_return',
      period_start: linked ? from : start,
      period_end: linked ? to : end,
    };
  });
  const [error, setError] = useState<string | null>(null);
  const [rangeError, setRangeError] = useState<{ readonly message: string } | null>(null);
  const [saving, setSaving] = useState(false);
  const formRef = useRef<HTMLFormElement>(null);
  const returnsPath = erpModulePath('finance', 'tax-returns');

  useEffect(() => {
    if (rangeError) focusFirstInvalid(formRef.current);
  }, [rangeError]);

  const submit = async (event: FormEvent) => {
    event.preventDefault();
    const start = draft['period_start'] ?? '';
    const end = draft['period_end'] ?? '';
    if (start > end) {
      setRangeError({ message: 'The period starts after it ends.' });
      return;
    }
    setSaving(true);
    setError(null);
    setRangeError(null);
    try {
      await callErpFunction('generateTaxReport', {
        report_type: draft['report_type'],
        period_start: start,
        period_end: end,
      });
      invalidateErpResources('entity:TaxReport:');
      toast.push('Tax return generated as a draft', 'success');
      void navigate(returnsPath);
    } catch (err) {
      setError(
        err instanceof Error && err.message ? err.message : 'Could not generate the return.',
      );
    } finally {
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
        {FIELDS.map((field) => (
          <Field
            key={field.key}
            label={field.label}
            required
            error={field.key === 'period_end' ? rangeError?.message : undefined}
          >
            <FieldInput
              field={field}
              value={draft[field.key] ?? ''}
              onChange={(value) => {
                if (field.type === 'date') setRangeError(null);
                setDraft((d) => ({ ...d, [field.key]: String(value) }));
              }}
            />
          </Field>
        ))}
        <div className="flex justify-end gap-2 pt-1">
          <Btn variant="ghost" onClick={() => void navigate(returnsPath)}>
            Cancel
          </Btn>
          <Btn variant="primary" type="submit" loading={saving}>
            {saving ? 'Generating…' : 'Generate return'}
          </Btn>
        </div>
      </ErpStack>
    </ErpPanel>
  );

  return (
    <ErpPage
      icon={FileSpreadsheetIcon}
      eyebrow="Finance"
      title="Generate tax return"
      description="Output tax on sales and invoices less input tax on bills, for one period, saved as a draft return."
    >
      {can('taxreport:view') ? (
        <SplitView
          inspectorTitle="Preview"
          width="26rem"
          inspectorResetKeys={[draft['period_start'], draft['period_end']]}
          inspector={
            <TaxReturnPreview from={draft['period_start'] ?? ''} to={draft['period_end'] ?? ''} />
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
