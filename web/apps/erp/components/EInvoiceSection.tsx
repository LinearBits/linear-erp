import { useEffect, useState } from 'react';
import { DownloadIcon, FileCodeIcon, RefreshCwIcon } from 'lucide-react';
import { Btn, Chip, chromeText, cn, useToast } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { countOf, formatDateTime } from '@erp/kit/format';
import { callErpFunction } from '@erp-platform/api/client';
import { downloadEInvoice } from '@erp-platform/api/documentPdf';
import { invalidateErpResources, useErpResource } from '@erp-platform/api/useErpResource';
import { useErpCan, useErpCompany } from '@erp/hooks/useErpSession';
import { ButtonLink } from './ButtonLink';
import { ErpFormError } from './ErpFormError';
import { LoadFailed } from './HubParts';
import { ErpSection } from './PageKit';

export interface EInvoiceProblem {
  /** Where it is put right. */
  readonly at: 'company' | 'customer' | 'invoice' | 'product';
  readonly message: string;
  readonly blocks: boolean;
}

interface EInvoiceAnswer {
  /** Blank while none was made. */
  readonly state: '' | 'ready' | 'submitted' | 'accepted' | 'rejected';
  readonly made_at?: string | undefined;
  readonly reference?: string | undefined;
  readonly messages?: readonly string[] | undefined;
  readonly changed?: boolean | undefined;
  readonly problems: readonly EInvoiceProblem[];
  readonly can_make: boolean;
  readonly reason?: string | undefined;
}

const STATES = {
  ready: { label: 'Ready', tone: 'good' },
  submitted: { label: 'Submitted', tone: 'warn' },
  accepted: { label: 'Accepted', tone: 'good' },
  rejected: { label: 'Rejected', tone: 'bad' },
} as const;

/** Statuses of a document that was never issued or was called off. */
const WITHOUT = new Set(['', 'draft', 'cancelled', 'voided']);

/**
 * The electronic form of an issued invoice or credit note: what is missing
 * before it can be made, the button that makes it, and the file. Shows nothing
 * for a supplier's bill or a document that was not issued.
 */
export function EInvoiceSection({
  id,
  type,
  status,
  customerId,
  className,
}: {
  readonly id: string;
  /** The record's `invoice_type`. */
  readonly type: string;
  readonly status: string;
  readonly customerId?: string | undefined;
  readonly className?: string | undefined;
}) {
  const can = useErpCan();
  const toast = useToast();
  const [busy, setBusy] = useState<'make' | 'download' | null>(null);
  const [error, setError] = useState<string | null>(null);
  const on =
    (type === 'sales' || type === 'credit_note') && !WITHOUT.has(status) && can('invoice:view');
  const read = useErpResource<EInvoiceAnswer>(
    on ? `fn:getEInvoice:${id}:${status}` : null,
    (signal) => callErpFunction('getEInvoice', { invoice_id: id }, signal),
  );
  // What is missing is put right on other pages: read it again after each visit.
  useEffect(() => () => invalidateErpResources(`fn:getEInvoice:${id}`), [id]);
  if (!on) return null;
  if (read.error && !read.data) {
    return (
      <LoadFailed
        bare
        title="Could not read the electronic invoice."
        error={read.error}
        onRetry={read.reload}
      />
    );
  }
  const doc = read.data;
  if (!doc) return null;

  const run = async (what: 'make' | 'download', work: () => Promise<unknown>, failed: string) => {
    if (busy) return;
    setBusy(what);
    setError(null);
    try {
      await work();
    } catch (err) {
      setError(err instanceof Error && err.message ? err.message : failed);
    } finally {
      setBusy(null);
    }
  };
  const make = () =>
    run(
      'make',
      async () => {
        await callErpFunction('makeEInvoice', {
          invoice_id: id,
          ...(doc.state ? { again: true } : {}),
        });
        invalidateErpResources(`fn:getEInvoice:${id}`);
        toast.push('Electronic invoice made', 'success');
      },
      'It was not made. Try again.',
    );

  const state = doc.state ? STATES[doc.state] : undefined;
  const missing = doc.problems.filter((problem) => problem.blocks);
  const remarks = doc.problems.filter((problem) => !problem.blocks);
  const again = doc.changed || doc.state === 'rejected';
  return (
    <ErpSection
      title="Electronic invoice"
      level={3}
      flush
      padded
      className={className}
      bodyClassName="flex flex-col gap-2"
    >
      {state ? (
        <p className={cn(chromeText.sm, 'm-0 flex flex-wrap items-center gap-2 text-ink')}>
          <Chip tone={state.tone}>{state.label}</Chip>
          {doc.made_at && (
            <span className="text-ink3">{`Made ${formatDateTime(doc.made_at)}`}</span>
          )}
        </p>
      ) : (
        <p className={cn(chromeText.sm, 'm-0 text-ink3')}>
          An XML file (UBL 2.1) that other accounting programs can read. You pass it on yourself; it
          is not sent to a tax office.
        </p>
      )}
      {doc.reference && (
        <p className={cn(chromeText.sm, 'm-0 break-words text-ink2')}>
          {`Reference ${doc.reference}`}
        </p>
      )}
      {(doc.messages ?? []).map((message) => (
        <p key={message} className={cn(chromeText.sm, 'm-0 break-words text-ink2')}>
          {message}
        </p>
      ))}
      {doc.reason && <p className={cn(chromeText.xs, 'm-0 text-ink3')}>{doc.reason}</p>}
      {missing.length > 0 && (
        <ProblemList
          title={`${countOf(missing.length, 'detail')} missing or wrong`}
          problems={missing}
          customerId={customerId}
        />
      )}
      {doc.can_make && remarks.length > 0 && (!doc.state || again) && (
        <ProblemList
          title={`${countOf(remarks.length, 'remark')}, you can still make it`}
          problems={remarks}
          customerId={customerId}
        />
      )}
      {error && <ErpFormError>{error}</ErpFormError>}
      {again && doc.can_make && (
        <p className={cn(chromeText.xs, 'm-0 text-ink3')}>
          {doc.changed
            ? 'A detail in it changed since. Make it again to have it say the same as your records.'
            : 'Put right what it says, then make it again.'}
        </p>
      )}
      <div className="flex flex-wrap gap-2 empty:hidden">
        {doc.state && !doc.reason && (
          <Btn
            variant="ghost"
            loading={busy === 'download'}
            disabled={busy !== null}
            icon={<DownloadIcon aria-hidden="true" className="size-3.5" />}
            onClick={() =>
              void run('download', () => downloadEInvoice(id), 'It did not download. Try again.')
            }
          >
            Download XML
          </Btn>
        )}
        {doc.can_make && (!doc.state || again) && (
          <Btn
            variant="ghost"
            loading={busy === 'make'}
            disabled={busy !== null}
            icon={
              doc.state ? (
                <RefreshCwIcon aria-hidden="true" className="size-3.5" />
              ) : (
                <FileCodeIcon aria-hidden="true" className="size-3.5" />
              )
            }
            onClick={() => void make()}
          >
            {doc.state ? 'Make it again' : 'Make electronic invoice'}
          </Btn>
        )}
      </div>
    </ErpSection>
  );
}

function ProblemList({
  title,
  problems,
  customerId,
}: {
  readonly title: string;
  readonly problems: readonly EInvoiceProblem[];
  readonly customerId?: string | undefined;
}) {
  const can = useErpCan();
  const company = useErpCompany();
  const at = (place: EInvoiceProblem['at']) => problems.some((problem) => problem.at === place);
  return (
    <details className={cn(chromeText.sm, 'text-ink2')}>
      <summary className="cursor-pointer text-ink">{title}</summary>
      <ul className="m-0 mt-1.5 flex list-disc flex-col gap-1 ps-4">
        {problems.map((problem) => (
          <li key={problem.message} className="break-words">
            {problem.message}
          </li>
        ))}
      </ul>
      <div className="mt-1.5 flex flex-wrap gap-2 empty:hidden">
        {company && at('company') && can('companies:view') && (
          <ButtonLink
            variant="quiet"
            to={`${erpModulePath('settings', 'companies')}?record=${encodeURIComponent(company.id)}`}
          >
            Company details
          </ButtonLink>
        )}
        {customerId && at('customer') && can('customers:view') && (
          <ButtonLink
            variant="quiet"
            to={`${erpModulePath('customers', 'directory')}?record=${encodeURIComponent(customerId)}`}
          >
            Customer details
          </ButtonLink>
        )}
      </div>
    </details>
  );
}
