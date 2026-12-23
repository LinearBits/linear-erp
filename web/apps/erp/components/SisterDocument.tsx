import { useState } from 'react';
import { ArrowRightIcon, FilePlus2Icon } from 'lucide-react';
import { areBackendCodesEnabled } from '@linearbits/sdk';
import { Btn, Chip, chromeText, cn, useToast } from '@linearbits/sdk/ui';
import { erpModulePath, erpPathInCompany } from '@erp/erpPaths';
import { formatDate, formatMoney } from '@erp/kit/format';
import { callErpFunction } from '@erp-platform/api/client';
import { invalidateErpResources, useErpResource } from '@erp-platform/api/useErpResource';
import { useErpBootstrap, useErpCan, useErpSession } from '@erp/hooks/useErpSession';
import { ButtonLink } from './ButtonLink';
import { ErpFormError } from './ErpFormError';
import { LoadFailed } from './HubParts';
import { ErpSection } from './PageKit';

/** One side of a pair of documents between two companies of a workspace. */
export interface SisterPaper {
  readonly id: string;
  readonly number: string;
  readonly type: string;
  readonly status: string;
  readonly date: string;
  readonly currency: string;
  readonly total: number;
}

export type SisterDocumentState =
  | 'matched'
  | 'no_bill'
  | 'draft_bill'
  | 'differs'
  | 'cancelled'
  | 'no_invoice';

interface SisterDocumentAnswer {
  readonly sister: boolean;
  /** False: the viewer has no role in the other company and learns nothing of it. */
  readonly known: boolean;
  readonly name?: string | undefined;
  readonly state?: SisterDocumentState | undefined;
  readonly company_id?: string | undefined;
  readonly other?: SisterPaper | null | undefined;
  readonly can_draft: boolean;
  readonly reason?: string | undefined;
  readonly sells_goods: boolean;
}

interface DraftedBill {
  readonly company_id: string;
  readonly name: string;
  readonly bill: SisterPaper;
  readonly already_there: boolean;
  readonly differs: boolean;
}

export const SISTER_STATES: Readonly<
  Record<SisterDocumentState, { readonly label: string; readonly tone: 'good' | 'warn' | 'bad' }>
> = {
  matched: { label: 'Both say the same', tone: 'good' },
  no_bill: { label: 'Not entered there yet', tone: 'warn' },
  draft_bill: { label: 'A draft there', tone: 'warn' },
  differs: { label: 'Totals differ', tone: 'bad' },
  cancelled: { label: 'One side is cancelled', tone: 'bad' },
  no_invoice: { label: 'No invoice there', tone: 'warn' },
};

/** The screen that shows a document of the other company, opening that company. */
export function sisterPaperPath(paper: SisterPaper, tenantId: string, companyId: string): string {
  const surfaces: Readonly<Record<string, readonly [string, string]>> = {
    purchase: ['finance', 'bills'],
    purchase_credit_note: ['finance', 'supplier-credits'],
    credit_note: ['sales', 'credit-notes'],
  };
  const [module, surface] = surfaces[paper.type] ?? ['sales', 'invoices'];
  return erpPathInCompany(
    `${erpModulePath(module, surface)}?record=${encodeURIComponent(paper.id)}`,
    tenantId,
    companyId,
  );
}

/** Drafts the other side of an issued invoice or credit note, or links the bill that is there. */
export async function draftSisterBill(
  invoiceId: string,
  sellerCompanyId?: string,
): Promise<DraftedBill> {
  const drafted = await callErpFunction<DraftedBill>('draftSisterBill', {
    invoice_id: invoiceId,
    ...(sellerCompanyId ? { company_id: sellerCompanyId } : {}),
  });
  for (const prefix of ['fn:getSisterDocument', 'entity:Invoice:']) invalidateErpResources(prefix);
  return drafted;
}

/** What to tell a person after `draftSisterBill`. */
export function draftedMessage({ name, bill, already_there, differs }: DraftedBill): string {
  const said = already_there
    ? `${name} already had it. The two are linked now.`
    : `Drafted in ${name}. Someone there issues it.`;
  return differs
    ? `${said} Its total is ${formatMoney(bill.total, bill.currency)}: check the two.`
    : said;
}

/**
 * An invoice, bill or credit note with another company of the workspace: the
 * document it is there, and the button that drafts it. Shows nothing for every
 * other document, and in a workspace with one company.
 */
export function SisterDocument({
  id,
  credit = false,
  className,
}: {
  readonly id: string;
  /** The document is a credit note, whose other side is a supplier credit. */
  readonly credit?: boolean | undefined;
  readonly className?: string | undefined;
}) {
  const can = useErpCan();
  const toast = useToast();
  const session = useErpSession();
  const bootstrap = useErpBootstrap().data;
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const on =
    (bootstrap?.companies ?? []).length > 1 &&
    areBackendCodesEnabled(['accounting'], bootstrap?.enabledModules) &&
    can('invoice:view');
  const read = useErpResource<SisterDocumentAnswer>(
    on ? `fn:getSisterDocument:${id}` : null,
    (signal) => callErpFunction('getSisterDocument', { invoice_id: id }, signal),
  );
  if (!on) return null;
  if (read.error && !read.data) {
    return (
      <LoadFailed
        bare
        title="Could not check the other company."
        error={read.error}
        onRetry={read.reload}
      />
    );
  }
  const doc = read.data;
  if (!doc?.sister) return null;

  const draft = async () => {
    if (busy) return;
    setBusy(true);
    setError(null);
    try {
      toast.push(draftedMessage(await draftSisterBill(id)), 'success');
    } catch (err) {
      setError(
        err instanceof Error && err.message ? err.message : 'It was not drafted. Try again.',
      );
    } finally {
      setBusy(false);
    }
  };

  const state = doc.state ? SISTER_STATES[doc.state] : undefined;
  const noun = credit ? 'supplier credit' : 'bill';
  const tenantId = session.status === 'ready' ? session.selection.tenantId : '';
  return (
    <ErpSection
      title="The other company"
      level={3}
      flush
      padded
      className={className}
      bodyClassName="flex flex-col gap-2"
    >
      {!doc.known || !doc.company_id ? (
        <p className={cn(chromeText.sm, 'm-0 text-ink3')}>
          This is with another company of your workspace that you have no role in.
        </p>
      ) : (
        <>
          <p className={cn(chromeText.sm, 'm-0 flex flex-wrap items-center gap-2 text-ink')}>
            <span className="font-medium">{doc.name}</span>
            {state && <Chip tone={state.tone}>{state.label}</Chip>}
          </p>
          {doc.other && (
            <p className={cn(chromeText.sm, 'm-0 text-ink2')}>
              {`${doc.other.number || `Draft ${noun}`}, ${formatDate(doc.other.date)}, `}
              <span className="erp-num">{formatMoney(doc.other.total, doc.other.currency)}</span>
            </p>
          )}
          {error && <ErpFormError>{error}</ErpFormError>}
          {doc.can_draft ? (
            <>
              <Btn
                variant="ghost"
                className="self-start"
                loading={busy}
                icon={<FilePlus2Icon aria-hidden="true" className="size-3.5" />}
                onClick={() => void draft()}
              >
                {busy ? 'Drafting…' : `Draft the ${noun} in ${doc.name}`}
              </Btn>
              {doc.sells_goods && (
                <p className={cn(chromeText.xs, 'm-0 text-ink3')}>
                  Products are billed there as plain lines. Goods it keeps in stock are received
                  there first.
                </p>
              )}
            </>
          ) : (
            doc.reason && <p className={cn(chromeText.xs, 'm-0 text-ink3')}>{doc.reason}</p>
          )}
          {doc.other && tenantId && (
            <ButtonLink
              variant="quiet"
              className="self-start"
              icon={<ArrowRightIcon aria-hidden="true" className="size-3.5 rtl:-scale-x-100" />}
              to={sisterPaperPath(doc.other, tenantId, doc.company_id)}
            >
              {`Open it in ${doc.name}`}
            </ButtonLink>
          )}
        </>
      )}
    </ErpSection>
  );
}
