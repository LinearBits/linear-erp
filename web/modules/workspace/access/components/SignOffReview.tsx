import { useId, useState, type FormEvent } from 'react';
import { ClipboardCheckIcon, HistoryIcon } from 'lucide-react';
import { Btn, chromeText, cn, Field, Skeleton, TextArea, useToast } from '@linearbits/sdk/ui';
import { dayMediumLabel } from '@erp/kit/days';
import { formatCount } from '@erp/kit/format';
import { callErpFunction } from '@erp-platform/api/client';
import { invalidateErpResources, useErpResource } from '@erp-platform/api/useErpResource';
import { DataTable } from '@erp/components/DataTable';
import { ErpFormError } from '@erp/components/ErpFormError';
import { LoadFailed } from '@erp/components/HubParts';
import { ErpSection } from '@erp/components/PageKit';
import { ReportCsvButton } from '@erp/components/ReportCsvButton';
import { Sheet } from '@erp/components/Sheet';
import { useUnsavedChanges } from '@erp/components/UnsavedChanges';
import {
  heldRoleName,
  heldRoleReach,
  pairKey,
  pairLabel,
  personName,
  REVIEW_CSV_HEADER,
  reviewCsvRows,
  type AccessReview,
  type PersonAccess,
  type SignedReview,
} from '../lib/duties';
import { errorText, formatDateTime } from '../lib/format';
import { When } from './When';

const people = (n: number) => `${formatCount(n)} ${n === 1 ? 'person' : 'people'}`;

/** Records that the list on screen was looked at. A list that changed since is refused. */
export function SignOffSheet({
  review,
  onClose,
}: {
  readonly review: AccessReview;
  readonly onClose: () => void;
}) {
  const toast = useToast();
  const formId = useId();
  const [note, setNote] = useState('');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const { guard, prompt } = useUnsavedChanges(note.trim() !== '');
  const close = () => guard(onClose);
  const holding = review.people.filter((p) => p.pairs.length > 0).length;

  const submit = async (event: FormEvent) => {
    event.preventDefault();
    setBusy(true);
    setError(null);
    try {
      await callErpFunction('signOffAccessReview', { fingerprint: review.fingerprint, note });
      invalidateErpResources('access:duties:review');
      toast.push('The review is signed off', 'success');
      onClose();
    } catch (err) {
      invalidateErpResources('access:duties:review');
      setError(errorText(err, 'Could not sign off the review.'));
    } finally {
      setBusy(false);
    }
  };

  return (
    <Sheet
      open
      onClose={busy ? () => undefined : close}
      title="Sign off who has access"
      subtitle="Records that you looked at this list today, with the list itself."
      footer={
        <>
          <Btn variant="quiet" disabled={busy} onClick={close}>
            Cancel
          </Btn>
          <Btn
            type="submit"
            form={formId}
            variant="primary"
            loading={busy}
            icon={<ClipboardCheckIcon className="size-3.5" />}
          >
            Sign off
          </Btn>
        </>
      }
    >
      <form id={formId} onSubmit={(e) => void submit(e)} className="flex flex-col gap-3">
        {error && <ErpFormError>{error}</ErpFormError>}
        <p className={cn(chromeText.sm, 'text-ink2')}>
          {`${people(review.people.length)} with access. ${
            holding > 0
              ? `${people(holding)} can do two things your company keeps apart. Say below why that is fine, or change their roles first.`
              : 'Nobody can do two things your company keeps apart.'
          }`}
        </p>
        <Field label="Note" hint="What you checked, or why something stays as it is.">
          <TextArea
            rows={4}
            maxLength={500}
            value={note}
            disabled={busy}
            onChange={(e) => setNote(e.target.value)}
          />
        </Field>
      </form>
      {prompt}
    </Sheet>
  );
}

function PersonThen({ person }: { readonly person: PersonAccess }) {
  const lastSeen = person.can_sign_in ? (
    <>
      {'Last sign-in '}
      <When value={person.last_sign_in} empty="never" />
    </>
  ) : (
    'Could not sign in'
  );
  return (
    <li className="flex flex-col gap-0.5 py-2">
      <span className={cn(chromeText.sm, 'font-medium text-ink')}>{personName(person)}</span>
      {person.roles.map((role, i) => (
        <span key={i} className={cn(chromeText.xs, 'text-ink2')}>
          {`${heldRoleName(role)} · ${heldRoleReach(role)}`}
        </span>
      ))}
      <span className={cn(chromeText.xs, 'text-ink3')}>{lastSeen}</span>
      {person.pairs.map((pair) => (
        <span key={pairKey(pair)} className={cn(chromeText.xs, 'text-warn')}>
          {pairLabel(pair)}
        </span>
      ))}
    </li>
  );
}

function SignedReviewSheet({
  review,
  onClose,
}: {
  readonly review: SignedReview;
  readonly onClose: () => void;
}) {
  const full = useErpResource(`access:duties:signed:${review.id}`, (signal) =>
    callErpFunction<SignedReview | null>('getSignedAccessReview', { id: review.id }, signal),
  );
  const rows = full.data?.people ?? [];
  return (
    <Sheet
      open
      onClose={onClose}
      title={`Signed off ${formatDateTime(review.at)}`}
      subtitle={review.signed_off_name ? `By ${review.signed_off_name}` : undefined}
      footer={
        <>
          <ReportCsvButton
            title={`Access review ${dayMediumLabel(review.at.slice(0, 10))}`}
            header={REVIEW_CSV_HEADER}
            rows={() => reviewCsvRows(rows)}
            disabled={!full.data}
          />
          <Btn variant="primary" onClick={onClose}>
            Done
          </Btn>
        </>
      }
    >
      <div className="flex flex-col gap-3">
        {review.note && (
          <p className={cn(chromeText.sm, 'whitespace-pre-wrap text-ink2')}>{review.note}</p>
        )}
        {full.error && !full.data ? (
          <LoadFailed title="The review could not load" error={full.error} onRetry={full.reload} />
        ) : !full.data ? (
          <div role="status" aria-label="Loading the review" className="flex flex-col gap-2">
            {[0, 1, 2].map((i) => (
              <Skeleton key={i} className="h-10 w-full" />
            ))}
          </div>
        ) : (
          <ul aria-label="Who had access" className="divide-y divide-edge">
            {rows.map((person) => (
              <PersonThen key={person.user_id} person={person} />
            ))}
          </ul>
        )}
      </div>
    </Sheet>
  );
}

/** The reviews somebody signed off, latest first. */
export function SignedReviews({ reviews }: { readonly reviews: readonly SignedReview[] }) {
  const [open, setOpen] = useState<SignedReview | null>(null);
  return (
    <ErpSection
      title="Signed off"
      icon={HistoryIcon}
      description="Each keeps the list as it was that day."
      landmark
    >
      <DataTable
        label="Signed off reviews"
        columns={[
          { key: 'at', header: 'When', render: (r) => <When value={r.at} /> },
          { key: 'who', header: 'By', render: (r) => r.signed_off_name || 'A removed account' },
          { key: 'people', header: 'People', render: (r) => formatCount(r.people_count) },
          {
            key: 'pairs',
            header: 'Held two things kept apart',
            render: (r) => formatCount(r.conflict_count),
          },
          {
            key: 'note',
            header: 'Note',
            render: (r) => <span className="line-clamp-2">{r.note || '—'}</span>,
          },
        ]}
        rows={reviews}
        rowKey={(r) => r.id}
        onRowActivate={setOpen}
        empty={{
          icon: <ClipboardCheckIcon />,
          title: 'No review signed off yet',
          hint: 'Look through People, then sign the list off. Auditors ask for this once or twice a year.',
        }}
      />
      {open && <SignedReviewSheet key={open.id} review={open} onClose={() => setOpen(null)} />}
    </ErpSection>
  );
}
