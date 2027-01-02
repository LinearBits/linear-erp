import { useRef, useState, type FormEvent } from 'react';
import { PrinterIcon } from 'lucide-react';
import { Btn, chromeText, cn, Field, TextInput, useToast } from '@linearbits/sdk/ui';
import { dayMediumLabel, localIsoDay } from '@erp/kit/days';
import { formatMoney } from '@erp/kit/format';
import { callErpFunction, getEntity } from '@erp-platform/api/client';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import { useReviewResource } from '@erp/components/useReviewResource';
import { ErpApiError } from '@erp-platform/api/http';
import { useErpCompany, useErpCurrency } from '@erp/hooks/useErpSession';
import { ErpFormError } from '@erp/components/ErpFormError';
import { PrintPreviewPanel } from '@erp/components/PrintHtmlPreview';
import { printElement } from '@erp/components/printFrame';
import { Sheet } from '@erp/components/Sheet';
import { useUnsavedChanges } from '@erp/components/UnsavedChanges';
import { LoadFailed as RefreshFailed } from '@erp/components/CommerceBlocks';
import type { WithholdingRow } from '../lib/withholding';
import { WithholdingCertificate } from './WithholdingCertificate';

const FORM_ID = 'withholding-certificate-form';

/** Shows and prints the certificate for the tax deducted from a supplier. */
export function PrintCertificateSheet({
  row,
  onClose,
}: {
  readonly row: WithholdingRow;
  readonly onClose: () => void;
}) {
  const toast = useToast();
  const currency = useErpCurrency();
  const company = useErpCompany();
  const paper = useRef<HTMLDivElement>(null);
  const record = useReviewResource(
    company?.id ? `entity:Company:withholding-certificate:${company.id}` : null,
    async (signal) => {
      try {
        return await getEntity('Company', company?.id ?? '', signal);
      } catch (err) {
        // This person may not see the record: the certificate goes without.
        if (err instanceof ErpApiError && [401, 403, 404].includes(err.status)) return null;
        throw err;
      }
    },
  );
  const print = () => {
    const element = paper.current?.querySelector<HTMLElement>('[data-paper]');
    if (!element || !printElement(element, `Certificate ${row.certificate_number}`)) {
      toast.push('The print window did not open. Try again.', 'error');
    }
  };
  const summaryRows: readonly (readonly [string, string])[] = [
    ['Certificate number', row.certificate_number],
    ['Certificate date', dayMediumLabel(row.certificate_date || row.date)],
    ['Payment', `${row.payment_number}, ${dayMediumLabel(row.date)}`],
    ...(row.document_number ? [['Bill', row.document_number] as const] : []),
    ['Tax type', row.type_name || row.type_code],
    ['Amount before VAT', formatMoney(row.base, currency)],
    ['Rate', `${row.rate}%`],
    ['Tax deducted', formatMoney(row.withheld, currency)],
  ];
  return (
    <Sheet
      open
      size="xl"
      onClose={onClose}
      title={`Certificate ${row.certificate_number}`}
      subtitle="Give it to the supplier: it proves the tax you paid on their behalf."
      footer={
        <>
          <Btn variant="quiet" onClick={onClose}>
            Close
          </Btn>
          <Btn
            variant="primary"
            icon={<PrinterIcon className="size-3.5" />}
            loading={record.loading && record.data === undefined}
            onClick={print}
          >
            Print
          </Btn>
        </>
      }
    >
      <div className="grid items-start gap-5 @2xl:grid-cols-[minmax(0,0.85fr)_minmax(0,1.15fr)]">
        <div className="flex flex-col gap-3">
          {record.error && (
            <RefreshFailed
              quiet
              what="your company details, so the certificate leaves out its address and tax number"
              error={record.error}
              onRetry={record.reload}
            />
          )}
          <dl className={cn(chromeText.sm, 'm-0 grid grid-cols-[auto_1fr] gap-x-4 gap-y-2')}>
            {summaryRows.map(([label, value]) => (
              <div key={label} className="contents">
                <dt className="text-ink3">{label}</dt>
                <dd className="erp-num m-0 text-end font-medium text-ink">{value}</dd>
              </div>
            ))}
          </dl>
          <p className={cn(chromeText.xs, 'm-0 text-ink3')}>
            The formatted A4 certificate on the right prints with your company letterhead and tax
            details.
          </p>
        </div>
        <PrintPreviewPanel badge="A4" hint="Prints without the surrounding screen.">
          <div
            ref={paper}
            className="overflow-hidden rounded-[var(--radius)] border border-edge shadow-sm"
          >
            <WithholdingCertificate
              row={row}
              company={record.data}
              companyName={company?.name ?? ''}
              currency={currency}
            />
          </div>
        </PrintPreviewPanel>
      </div>
    </Sheet>
  );
}

/** Records the certificate a customer sent for the tax it deducted (`recordWithholdingCertificate`). */
export function RecordCertificateSheet({
  row,
  onClose,
}: {
  readonly row: WithholdingRow;
  readonly onClose: () => void;
}) {
  const toast = useToast();
  const [initial] = useState({ number: row.certificate_number, date: row.certificate_date });
  const [draft, setDraft] = useState(initial);
  const submitting = useRef(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [missing, setMissing] = useState(false);
  const { guard, prompt } = useUnsavedChanges(
    draft.number !== initial.number || draft.date !== initial.date,
    { body: 'The certificate you entered has not been saved.' },
  );
  const close = () => {
    if (!busy) guard(onClose);
  };

  const submit = async (event: FormEvent) => {
    event.preventDefault();
    if (busy || submitting.current) return;
    const number = draft.number.trim();
    if (!number && !initial.number) {
      setMissing(true);
      return;
    }
    submitting.current = true;
    setBusy(true);
    setError(null);
    try {
      await callErpFunction('recordWithholdingCertificate', {
        payment_id: row.payment_id,
        certificate_number: number,
        ...(number && draft.date ? { certificate_date: draft.date } : {}),
      });
      invalidateErpResources('fn:getWithholdingReport:');
      invalidateErpResources('entity:Payment:');
      toast.push(number ? 'Certificate recorded' : 'Certificate removed', 'success');
      onClose();
    } catch (err) {
      setError(
        err instanceof Error && err.message
          ? err.message
          : 'The certificate was not saved. Try again.',
      );
    } finally {
      submitting.current = false;
      setBusy(false);
    }
  };

  return (
    <Sheet
      open
      onClose={close}
      title={`Certificate for ${row.payment_number}`}
      subtitle={`${row.party_name} kept tax back from this payment. Their certificate lets you take it off your own tax.`}
      footer={
        <>
          <Btn variant="quiet" disabled={busy} onClick={close}>
            Cancel
          </Btn>
          <Btn type="submit" form={FORM_ID} variant="primary" loading={busy}>
            {busy ? 'Saving…' : 'Save'}
          </Btn>
        </>
      }
    >
      <form
        id={FORM_ID}
        noValidate
        onSubmit={(e) => void submit(e)}
        className="flex flex-col gap-3"
      >
        {error && <ErpFormError>{error}</ErpFormError>}
        <Field
          label="Certificate number"
          required
          hint={initial.number ? 'Clear it to take the certificate off.' : undefined}
          error={missing ? 'Enter the number on the certificate.' : undefined}
        >
          <TextInput
            placeholder="WHT-0418"
            value={draft.number}
            maxLength={100}
            autoComplete="off"
            onChange={(e) => {
              setMissing(false);
              setDraft((d) => ({ ...d, number: e.target.value }));
            }}
          />
        </Field>
        <Field label="Date on the certificate">
          <TextInput
            type="date"
            value={draft.date}
            max={localIsoDay()}
            onChange={(e) => setDraft((d) => ({ ...d, date: e.target.value }))}
          />
        </Field>
      </form>
      {prompt}
    </Sheet>
  );
}
