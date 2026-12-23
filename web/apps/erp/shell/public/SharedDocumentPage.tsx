import { useEffect, useRef, useState } from 'react';
import { FileXIcon } from 'lucide-react';
import {
  Btn,
  chromeText,
  cn,
  EmptyState,
  Field,
  Skeleton,
  TextArea,
  TextInput,
} from '@linearbits/sdk/ui';
import { ErpApiError } from '@erp-platform/api/http';
import { ErpFormError } from '@erp/components/ErpFormError';
import { ConfirmDialog } from '@erp/components/Sheet';
import {
  answerQuotation,
  downloadSharedPdf,
  fetchSharedDocument,
  type QuotationAnswer,
  type SharedDocument,
} from '@erp/platform/sharedDocumentApi';
import { CompanyPage, CompanyPanel, useCompanyPageTitle, usePageToken } from './CompanyPage';
import { DocumentView, said } from './DocumentView';

/** `/erp/shared#<token>`: one document, for whoever has its link. */
export function SharedDocumentPage() {
  const token = usePageToken();
  return <Shared key={token} token={token} />;
}

function Shared({ token }: { readonly token: string }) {
  const [doc, setDoc] = useState<SharedDocument | null>(null);
  const [error, setError] = useState<{ gone: boolean; text: string } | null>(null);
  const [attempt, setAttempt] = useState(0);
  useCompanyPageTitle(doc ? `${doc.title} ${doc.number}` : 'Document', doc?.seller.name);

  useEffect(() => {
    const ctrl = new AbortController();
    setError(null);
    fetchSharedDocument(token, ctrl.signal)
      .then((next) => {
        if (!ctrl.signal.aborted) setDoc(next);
      })
      .catch((err: unknown) => {
        if (ctrl.signal.aborted) return;
        const gone = err instanceof ErpApiError && err.status === 404;
        if (gone) setDoc(null);
        setError({ gone, text: said(err, 'The document could not be opened.') });
      });
    return () => ctrl.abort();
  }, [token, attempt]);

  if (doc)
    return (
      <OpenDocument
        token={token}
        doc={doc}
        problem={error?.text ?? null}
        onChange={setDoc}
        onReload={() => setAttempt((n) => n + 1)}
      />
    );
  return (
    <CompanyPage title="Document">
      <CompanyPanel>
        {error ? (
          <EmptyState
            icon={<FileXIcon />}
            title={error.text}
            {...(error.gone
              ? {}
              : {
                  action: (
                    <Btn variant="primary" onClick={() => setAttempt((n) => n + 1)}>
                      Try again
                    </Btn>
                  ),
                })}
          />
        ) : (
          <div role="status" aria-label="Opening the document" className="flex flex-col gap-3">
            <Skeleton className="h-10 w-1/2" />
            <Skeleton className="h-64 w-full" />
          </div>
        )}
      </CompanyPanel>
    </CompanyPage>
  );
}

function OpenDocument({
  token,
  doc,
  problem,
  onChange,
  onReload,
}: {
  readonly token: string;
  readonly doc: SharedDocument;
  readonly problem: string | null;
  readonly onChange: (doc: SharedDocument) => void;
  readonly onReload: () => void;
}) {
  return (
    <DocumentView
      doc={doc}
      savePdf={() => downloadSharedPdf(token)}
      problem={problem}
      note={<QuotationNote doc={doc} />}
    >
      {doc.quotation?.state === 'open' && (
        <AnswerForm token={token} doc={doc} onAnswered={onChange} onReload={onReload} />
      )}
      {doc.expires_at && (
        <p className={cn(chromeText.sm, 'm-0 text-ink3')}>
          {`This link works until ${new Intl.DateTimeFormat(undefined, {
            dateStyle: 'long',
          }).format(
            new Date(Date.parse(doc.expires_at) - 1000),
          )}. Anyone who has it can open this document.`}
        </p>
      )}
    </DocumentView>
  );
}

function answeredAt(at: string): string {
  return new Intl.DateTimeFormat(undefined, { dateStyle: 'long', timeStyle: 'short' }).format(
    new Date(at),
  );
}

/** Where a quotation stands, before the reader looks through it. */
function QuotationNote({ doc }: { readonly doc: SharedDocument }) {
  const quotation = doc.quotation;
  if (!quotation) return null;
  const { state, name, at } = quotation;
  const by = name && at ? ` by ${name} on ${answeredAt(at)}` : '';
  const text = {
    open: 'Read it through. You can accept or decline it below.',
    accepted: `This quotation was accepted${by}.`,
    declined: `This quotation was declined${by}.`,
    expired: 'This quotation is no longer valid. Ask for a new one.',
    cancelled: 'This quotation was cancelled.',
  }[state];
  return (
    <p role="status" className="m-0 text-sm font-medium wrap-anywhere text-ink">
      {text}
    </p>
  );
}

function AnswerForm({
  token,
  doc,
  onAnswered,
  onReload,
}: {
  readonly token: string;
  readonly doc: SharedDocument;
  readonly onAnswered: (doc: SharedDocument) => void;
  readonly onReload: () => void;
}) {
  const nameField = useRef<HTMLInputElement>(null);
  const [name, setName] = useState('');
  const [note, setNote] = useState('');
  const [nameless, setNameless] = useState(false);
  const [asking, setAsking] = useState<QuotationAnswer['decision'] | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<{ text: string; stale: boolean } | null>(null);

  const ask = (decision: QuotationAnswer['decision']) => {
    setError(null);
    if (name.trim().length < 2) {
      setNameless(true);
      nameField.current?.focus();
      return;
    }
    setAsking(decision);
  };
  const send = async () => {
    if (!asking || busy) return;
    setBusy(true);
    try {
      onAnswered(
        await answerQuotation({ token, decision: asking, name, note, version: doc.version }),
      );
    } catch (err) {
      setError({
        text: said(err, 'Your answer was not sent. Please try again.'),
        stale: err instanceof ErpApiError && err.status === 409,
      });
    } finally {
      setAsking(null);
      setBusy(false);
    }
  };
  const accepting = asking === 'accepted';

  return (
    <CompanyPanel label="Your answer">
      <h2 className="m-0 text-base font-semibold text-ink">Your answer</h2>
      {error && (
        <div className="flex flex-col items-start gap-2">
          <ErpFormError>{error.text}</ErpFormError>
          {error.stale && (
            <Btn variant="ghost" onClick={onReload}>
              Show the current quotation
            </Btn>
          )}
        </div>
      )}
      <Field label="Your full name" required {...(nameless ? { error: 'Enter your name.' } : {})}>
        <TextInput
          ref={nameField}
          required
          maxLength={120}
          autoComplete="name"
          value={name}
          onChange={(e) => {
            setName(e.target.value);
            setNameless(false);
          }}
        />
      </Field>
      <Field label="Note (optional)">
        <TextArea
          rows={3}
          maxLength={1000}
          value={note}
          onChange={(e) => setNote(e.target.value)}
        />
      </Field>
      <div className="flex flex-wrap gap-2">
        <Btn variant="primary" disabled={busy} onClick={() => ask('accepted')}>
          Accept quotation
        </Btn>
        <Btn variant="ghost" disabled={busy} onClick={() => ask('declined')}>
          Decline
        </Btn>
      </div>
      <p className={cn(chromeText.sm, 'm-0 text-ink3')}>
        Your name, the time and your internet address are kept with your answer.
      </p>
      <ConfirmDialog
        open={asking !== null}
        title={accepting ? `Accept ${doc.title} ${doc.number}?` : 'Decline this quotation?'}
        body={
          accepting
            ? `You accept it as ${name.trim()}. An answer cannot be changed here afterwards.`
            : `You decline it as ${name.trim()}. An answer cannot be changed here afterwards.`
        }
        confirmLabel={accepting ? 'Accept' : 'Decline'}
        cancelLabel="Go back"
        tone={accepting ? 'primary' : 'danger'}
        busy={busy}
        onConfirm={() => void send()}
        onClose={() => setAsking(null)}
      />
    </CompanyPanel>
  );
}
