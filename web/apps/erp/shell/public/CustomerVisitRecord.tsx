import { useEffect, useRef, type ReactNode } from 'react';
import { ArrowLeftIcon } from 'lucide-react';
import { Btn, chromeText, cn, EmptyState, Skeleton } from '@linearbits/sdk/ui';
import { ErpApiError } from '@erp-platform/api/http';
import { StatusChip } from '@erp/components/CommerceBlocks';
import {
  downloadMyDocument,
  fetchMyDocument,
  fetchMyDocumentPaid,
  fetchMyTicket,
  keepPaying,
  payMyDocument,
  type CustomerPageCompany,
  type PaperOf,
} from '@erp/platform/customerPageApi';
import { CompanyPage, CompanyPanel } from './CompanyPage';
import { ticketStatus } from './CustomerVisitLists';
import { DocumentView, said } from './DocumentView';
import { PayOnline, usePaidRead, type CameBack } from './OnlinePayment';
import { useGuestRead } from './useGuestRead';

function BackButton({ onBack }: { readonly onBack: () => void }) {
  return (
    <Btn
      variant="ghost"
      icon={<ArrowLeftIcon aria-hidden="true" className="size-4 rtl:rotate-180" />}
      onClick={onBack}
    >
      Back
    </Btn>
  );
}

/** One record of the visit, read when it is opened. */
function useRecord<T>(
  key: readonly unknown[],
  read: (signal: AbortSignal) => Promise<T>,
  onGone: () => void,
) {
  const { data, error: failure, retry } = useGuestRead(key, read);
  const tell = useRef(onGone);
  tell.current = onGone;
  useEffect(() => {
    // The record is gone, or the visit is: reading the page again tells.
    if (failure instanceof ErpApiError && failure.status === 404) tell.current();
  }, [failure]);
  return { data, error: failure ? said(failure, 'This could not be opened.') : null, retry };
}

function Waiting({
  company,
  title,
  error,
  onBack,
  onRetry,
}: {
  readonly company: CustomerPageCompany;
  readonly title: string;
  readonly error: string | null;
  readonly onBack: () => void;
  readonly onRetry: () => void;
}): ReactNode {
  return (
    <CompanyPage company={company} title={title} actions={<BackButton onBack={onBack} />}>
      <CompanyPanel>
        {error ? (
          <EmptyState
            title={error}
            action={
              <Btn variant="primary" onClick={onRetry}>
                Try again
              </Btn>
            }
          />
        ) : (
          <div role="status" aria-label="Opening" className="flex flex-col gap-3">
            <Skeleton className="h-10 w-1/2" />
            <Skeleton className="h-64 w-full" />
          </div>
        )}
      </CompanyPanel>
    </CompanyPage>
  );
}

interface RecordProps {
  readonly session: string;
  readonly company: CustomerPageCompany;
  readonly onBack: () => void;
  readonly onGone: () => void;
}

export function MyDocument({
  session,
  paper,
  company,
  cameBack,
  onBack,
  onGone,
}: RecordProps & {
  readonly paper: PaperOf;
  /** The customer has just come back from paying this paper. */
  readonly cameBack: CameBack | null;
}) {
  const paid = usePaidRead(
    cameBack,
    (signal) => fetchMyDocument(session, paper, signal),
    (signal) => fetchMyDocumentPaid(session, paper, signal),
  );
  const doc = useRecord(
    ['customer-document', session, paper.document, paper.id],
    paid.read,
    onGone,
  );
  if (!doc.data)
    return (
      <Waiting
        company={company}
        title="Document"
        error={doc.error}
        onBack={onBack}
        onRetry={doc.retry}
      />
    );
  return (
    <DocumentView
      doc={doc.data}
      savePdf={() => downloadMyDocument(session, paper)}
      actions={<BackButton onBack={onBack} />}
      note={
        <PayOnline
          doc={doc.data}
          cameBack={cameBack}
          start={() => {
            keepPaying(paper);
            return payMyDocument(session, paper);
          }}
          onCheck={() => {
            paid.askNext();
            doc.retry();
          }}
        />
      }
    />
  );
}

export function MyTicket({
  session,
  id,
  company,
  onBack,
  onGone,
}: RecordProps & { readonly id: string }) {
  const read = useRecord(
    ['customer-ticket', session, id],
    (signal) => fetchMyTicket(session, id, signal),
    onGone,
  );
  const ticket = read.data;
  if (!ticket)
    return (
      <Waiting
        company={company}
        title="Support request"
        error={read.error}
        onBack={onBack}
        onRetry={read.retry}
      />
    );
  const at = new Intl.DateTimeFormat(undefined, { dateStyle: 'medium', timeStyle: 'short' });
  const messages = ticket.messages ?? [];
  return (
    <CompanyPage company={company} title={ticket.subject} actions={<BackButton onBack={onBack} />}>
      <CompanyPanel>
        <p className={cn(chromeText.sm, 'm-0 flex flex-wrap items-center gap-2 text-ink3')}>
          <StatusChip option={ticketStatus(ticket.status)} />
          {[ticket.number, `Opened ${at.format(new Date(ticket.opened_at))}`]
            .filter(Boolean)
            .join(' · ')}
        </p>
        {messages.length === 0 ? (
          <EmptyState title="No answers yet" />
        ) : (
          <ol aria-label="Messages" className="m-0 flex list-none flex-col gap-3 p-0">
            {messages.map((message, index) => (
              <li
                key={index}
                className={cn(
                  'max-w-[90%] rounded-md border border-edge p-3',
                  message.mine ? 'self-end bg-panel2' : 'self-start',
                )}
              >
                <p className={cn(chromeText.sm, 'm-0 mb-1 text-ink3')}>
                  {`${message.mine ? 'You' : company.name}, ${at.format(new Date(message.at))}`}
                </p>
                <p dir="auto" className="m-0 text-sm whitespace-pre-line wrap-anywhere text-ink">
                  {message.text}
                </p>
              </li>
            ))}
          </ol>
        )}
        <p className={cn(chromeText.sm, 'm-0 text-ink3')}>
          {`To add something, contact ${company.name}. This page only shows the request.`}
        </p>
      </CompanyPanel>
    </CompanyPage>
  );
}
