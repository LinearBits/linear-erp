import { useRef, useState, type ReactNode } from 'react';
import { DownloadIcon } from 'lucide-react';
import {
  Btn,
  chromeText,
  cn,
  Field,
  INPUT_CLS,
  TextConfirmDialog,
  useToast,
} from '@linearbits/sdk/ui';
import { useReviewResource } from '@erp/components/useReviewResource';
import { useErpCan } from '@erp/hooks/useErpSession';
import { ErpFormError } from '@erp/components/ErpFormError';
import { LoadFailed } from '@erp/components/HubParts';
import { ConfirmDialog, Sheet } from '@erp/components/Sheet';
import {
  decidePrivacyRequest,
  getPrivacyRequest,
  heldText,
  isOverdue,
  KIND_LABEL,
  namesRule,
  PERSON_LABEL,
  PRIVACY_KEY,
  privacyCopyLink,
  type HeldRecords,
  type PrivacyRequestDetails,
} from '../lib/privacy';
import { errorText, formatDay } from '../lib/format';
import { SettingsSkeleton } from '../components/SettingsSection';

const headingCls = cn(chromeText.sm, 'm-0 font-semibold text-ink');

function Fact({ label, children }: { readonly label: string; readonly children: ReactNode }) {
  return (
    <div className="flex min-w-0 flex-col gap-0.5">
      <dt className={cn(chromeText.xs, 'text-ink3')}>{label}</dt>
      <dd className={cn(chromeText.sm, 'm-0 wrap-anywhere text-ink')}>{children}</dd>
    </div>
  );
}

function HeldList({
  title,
  rows,
}: {
  readonly title: string;
  readonly rows: readonly HeldRecords[];
}) {
  return (
    <section className="flex flex-col gap-1">
      <h3 className={headingCls}>{title}</h3>
      <ul aria-label={title} className="m-0 list-none divide-y divide-border-muted p-0">
        {rows.map((row) => (
          <li
            key={row.label}
            className={cn(chromeText.sm, 'flex flex-wrap justify-between gap-x-3 py-1.5')}
          >
            <span className="text-ink">{row.label}</span>
            <span className="erp-num text-ink3">{heldText(row)}</span>
          </li>
        ))}
      </ul>
    </section>
  );
}

/** One request: what the company holds about the person, what is in the way, and the answer. */
export function PrivacyRequestSheet({
  id,
  onClose,
}: {
  readonly id: string;
  readonly onClose: () => void;
}) {
  const details = useReviewResource(`${PRIVACY_KEY}request:${id}`, (signal) =>
    getPrivacyRequest(id, signal),
  );
  const error = details.lastError || details.error;
  if (details.data?.id === id)
    return (
      <Answer
        request={details.data}
        onClose={onClose}
        unavailable={details.loading || Boolean(error)}
        error={error}
        reload={details.reload}
      />
    );
  return (
    <Sheet open onClose={onClose} title="Privacy request">
      {error || details.data ? (
        <LoadFailed
          bare
          title="This request could not load"
          error={error || 'The returned request does not match this record.'}
          onRetry={details.reload}
        />
      ) : (
        <SettingsSkeleton />
      )}
    </Sheet>
  );
}

function Answer({
  request,
  onClose,
  error: readError,
  reload,
  unavailable,
}: {
  readonly request: PrivacyRequestDetails;
  readonly onClose: () => void;
  readonly error: string | null;
  readonly reload: () => void;
  readonly unavailable: boolean;
}) {
  const can = useErpCan();
  const toast = useToast();
  const [asking, setAsking] = useState<'erase' | 'refuse' | null>(null);
  const [reason, setReason] = useState('');
  const [busy, setBusy] = useState(false);
  const writing = useRef(false);
  const [answered, setAnswered] = useState(false);
  const [snapshot, setSnapshot] = useState(request);
  const [error, setError] = useState<string | null>(null);
  const open = request.status === 'open';
  const erase = request.kind === 'erase';
  const canDecide = open && !answered && can('privacyrequest:approve');
  const blocked = request.blockers.length > 0;
  const written = reason.trim().length >= 3;
  const person = request.person_name.trim() || 'this person';
  const canDownload =
    !erase && request.status !== 'refused' && (!open || !answered) && can('privacyrequest:export');
  const canErase =
    erase && canDecide && request.can_approve && !blocked && (!request.needs_reason || written);
  if (request !== snapshot) {
    setSnapshot(request);
    if (JSON.stringify(request) !== JSON.stringify(snapshot)) {
      setAsking(null);
      setReason('');
      setError(null);
    }
  }
  if (asking && (unavailable || !canDecide || (asking === 'erase' && !canErase))) setAsking(null);

  const run = async (work: () => Promise<void>, failed: string) => {
    if (unavailable || writing.current) return;
    writing.current = true;
    setBusy(true);
    setError(null);
    try {
      await work();
    } catch (err) {
      setError(errorText(err, failed));
    } finally {
      writing.current = false;
      setBusy(false);
      setAsking(null);
    }
  };
  const download = () =>
    canDownload &&
    run(async () => {
      window.location.assign(await privacyCopyLink(request.id));
      if (open) setAnswered(true);
      toast.push('The copy is downloading. Send it to the person safely.', 'success');
    }, 'The copy could not be made.');
  const decide = (decision: 'erase' | 'refuse') =>
    (decision === 'erase' ? canErase : canDecide && written) &&
    run(
      async () => {
        await decidePrivacyRequest(request.id, decision, reason);
        setAnswered(true);
        toast.push(
          decision === 'erase' ? `${request.person_name} is erased` : 'The request is refused',
          'success',
        );
        setReason('');
      },
      decision === 'erase' ? 'Nothing was erased.' : 'The request was not refused.',
    );

  const status =
    request.status === 'completed'
      ? erase
        ? 'Erased'
        : 'Copy handed over'
      : request.status === 'refused'
        ? 'Refused'
        : isOverdue(request)
          ? `Overdue since ${formatDay(request.due_on)}`
          : `Answer by ${formatDay(request.due_on)}`;

  return (
    <Sheet
      open
      size="lg"
      onClose={onClose}
      dirty={reason.trim() !== ''}
      discardBody="The reason you wrote has not been saved."
      busy={busy}
      title={request.person_name || 'Privacy request'}
      subtitle={`${PERSON_LABEL[request.person_kind]} · ${KIND_LABEL[request.kind]}`}
      footer={
        <>
          {canDecide && (
            <Btn
              variant="quiet"
              disabled={busy || unavailable || !written}
              title={written ? undefined : 'Write the reason first'}
              onClick={() => setAsking('refuse')}
            >
              Refuse
            </Btn>
          )}
          {canDownload && (
            <Btn
              variant="primary"
              loading={busy}
              disabled={unavailable}
              icon={<DownloadIcon className="size-3.5" />}
              onClick={() => void download()}
            >
              Download the copy
            </Btn>
          )}
          {erase && canDecide && request.can_approve && (
            <Btn
              variant="danger"
              disabled={unavailable || !canErase}
              loading={busy}
              onClick={() => setAsking('erase')}
            >
              Erase for good
            </Btn>
          )}
        </>
      }
    >
      <div className="grid grid-cols-1 gap-5 lg:grid-cols-2">
        <div className="flex min-w-0 flex-col gap-4">
          {error && <ErpFormError>{error}</ErpFormError>}
          {readError && (
            <LoadFailed
              title="Could not refresh this request"
              error={readError}
              onRetry={reload}
              bare
            />
          )}
          <dl className="m-0 grid grid-cols-2 gap-3 rounded-[var(--radius)] border border-edge bg-surface-75 p-3">
            <Fact label="Status">
              {open && answered ? 'Answered. Refresh to see the latest status.' : status}
            </Fact>
            <Fact label="Asked on">{formatDay(request.received_on)}</Fact>
            <Fact label="Recorded by">{request.requested_by || '—'}</Fact>
            {request.decided_at && (
              <Fact label="Answered">
                {[formatDay(request.decided_at), request.decided_by].filter(Boolean).join(' by ')}
              </Fact>
            )}
          </dl>
          {request.note && (
            <p className={cn(chromeText.sm, 'm-0 whitespace-pre-line text-ink2')}>{request.note}</p>
          )}
          {request.decision_note && (
            <p className={cn(chromeText.sm, 'm-0 whitespace-pre-line text-ink2')}>
              Reason: {request.decision_note}
            </p>
          )}

          {open && blocked && (
            <section role="status" className="flex flex-col gap-1">
              <h3 className={headingCls}>Settle this first</h3>
              <ul className={cn(chromeText.sm, 'm-0 list-disc ps-5 text-warn')}>
                {request.blockers.map((blocker) => (
                  <li key={blocker}>{blocker}</li>
                ))}
              </ul>
            </section>
          )}

          {canDecide && (
            <Field
              label="Reason"
              hint={
                erase && !request.can_approve
                  ? 'You recorded this request, so somebody else has to approve the erasure. You can refuse it with a reason.'
                  : request.needs_reason
                    ? 'Nobody else here can check this, so write why you erase it yourself. To refuse, write why.'
                    : 'Needed to refuse.'
              }
            >
              <textarea
                className={INPUT_CLS}
                rows={3}
                maxLength={1000}
                disabled={busy || unavailable}
                value={reason}
                onChange={(e) => setReason(e.target.value)}
              />
            </Field>
          )}
        </div>

        <div className="flex min-w-0 flex-col gap-4">
          {open && request.held.length > 0 && (
            <HeldList title="What you keep about them" rows={request.held} />
          )}
          {request.removed.length > 0 && (
            <HeldList title="What was cleaned" rows={request.removed} />
          )}

          {open && erase && (
            <div className={cn(chromeText.sm, 'flex flex-col gap-2 text-ink2')}>
              <p className="m-0">
                Email, phone, address, notes, photos and bank details are removed. Sales, invoices
                and pay stay with the same amounts.{' '}
                {namesRule(request.keep_names_years, request.replacement)}
              </p>
              <p className="m-0">
                A name somebody typed into another note, such as a product or an expense, is not
                found. Search for it yourself. Copies you downloaded earlier are not changed.
              </p>
            </div>
          )}
          {request.names_kept_until && (
            <p className={cn(chromeText.sm, 'm-0 text-ink2')}>
              The name stays on invoices, payments and payslips until{' '}
              {formatDay(request.names_kept_until)} at the latest, then it is replaced.
            </p>
          )}
          {open && !erase && (
            <p className={cn(chromeText.sm, 'm-0 text-ink2')}>
              The copy is a ZIP file with one spreadsheet for each kind of record and the person’s
              files. Details of other people and your own costs are left out.
            </p>
          )}
        </div>
      </div>
      <TextConfirmDialog
        open={asking === 'erase'}
        title={`Erase ${person}?`}
        description="Their details are replaced in every record of this company. Nobody can bring them back."
        confirmString={person}
        confirmLabel="Erase for good"
        loading={busy}
        onClose={() => setAsking(null)}
        onConfirm={() => void decide('erase')}
      />
      <ConfirmDialog
        open={asking === 'refuse'}
        title="Refuse this request?"
        body="The request is closed with your reason, and nothing is changed. Tell the person why."
        confirmLabel="Refuse"
        busy={busy}
        onClose={() => setAsking(null)}
        onConfirm={() => void decide('refuse')}
      />
    </Sheet>
  );
}
