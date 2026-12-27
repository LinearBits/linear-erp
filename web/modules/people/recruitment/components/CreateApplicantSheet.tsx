import { useEffect, useId, useRef, useState, type FormEvent } from 'react';
import { Link, useNavigate } from 'react-router-dom';
import { RefreshCwIcon } from 'lucide-react';
import {
  Btn,
  chromeText,
  cn,
  Field,
  INPUT_CLS,
  TextArea,
  TextInput,
  useToast,
} from '@linearbits/sdk/ui';
import type { ApplicantHandoff } from '@/lib/resume/applicantHandoff';
import { localIsoDay } from '@erp/kit/days';
import { createEntity, listEntities } from '@erp-platform/api/client';
import { invalidateErpResources, useErpResource } from '@erp-platform/api/useErpResource';
import { ErpFormError, focusFirstInvalid } from '@erp/components/ErpFormError';
import { rescueFocus } from '@erp/components/focusRescue';
import { Sheet } from '@erp/components/Sheet';
import { useUnsavedChanges } from '@erp/components/UnsavedChanges';
import {
  applicantDraft,
  applicantPayload,
  resumeLinkOptions,
  type ApplicantDraft,
} from '../lib/applicant';
import { applicationLink, errorText, recruitmentPath } from '../lib/links';

interface Opening {
  readonly id: string;
  readonly label: string;
}

async function loadOpenings(signal: AbortSignal): Promise<readonly Opening[]> {
  const page = await listEntities('JobPosting', {
    filter: { status: 'active' },
    sort: 'name',
    size: 100,
    fields: ['id', 'name', 'department', 'location'],
    signal,
  });
  return page.items.flatMap((record) => {
    if (typeof record.id !== 'string') return [];
    const name = typeof record['name'] === 'string' ? record['name'] : 'Untitled opening';
    const where = [record['department'], record['location']].filter(
      (value): value is string => typeof value === 'string' && value.trim() !== '',
    );
    return [{ id: record.id, label: where.length > 0 ? `${name} · ${where.join(', ')}` : name }];
  });
}

/**
 * Files a résumé handed over by the résumé parser as an application
 * (`JobApplication`): the candidate's name and email, an open posting, the
 * applied date, an optional résumé link, and the parser's notes digest.
 * Closing after edits asks first. With a single open posting, that posting is
 * chosen. `onClose` gets the new application's id when one was filed.
 */
export function CreateApplicantSheet({
  handoff,
  onClose,
}: {
  readonly handoff: ApplicantHandoff;
  readonly onClose: (createdId?: string) => void;
}) {
  const toast = useToast();
  const navigate = useNavigate();
  const formId = useId();
  const linksId = useId();
  const formRef = useRef<HTMLFormElement>(null);
  const openingRef = useRef<HTMLSelectElement>(null);
  const [initial] = useState<ApplicantDraft>(() => applicantDraft(handoff, localIsoDay()));
  const [draft, setDraft] = useState<ApplicantDraft>(initial);
  const [error, setError] = useState<{
    readonly message: string;
    readonly field: keyof ApplicantDraft | null;
  } | null>(null);
  const [saving, setSaving] = useState(false);
  const openings = useErpResource('entity:JobPosting:intake-open', loadOpenings);
  const links = resumeLinkOptions(handoff);
  const onlyOpening = openings.data?.length === 1 ? openings.data[0] : undefined;
  const jobPostingId = draft.job_posting_id || (onlyOpening?.id ?? '');
  const dirty = (Object.keys(initial) as (keyof ApplicantDraft)[]).some(
    (key) => draft[key] !== initial[key],
  );
  const { guard, prompt } = useUnsavedChanges(dirty);
  const openingsError = openings.lastError ?? null;

  useEffect(() => {
    if (!openings.loading) rescueFocus(openingRef);
  }, [openings.loading]);
  const close = () => {
    if (!saving) guard(() => onClose());
  };

  const set = (key: keyof ApplicantDraft) => (value: string) => {
    setDraft((current) => ({ ...current, [key]: value }));
    if (error?.field === key) setError(null);
  };
  const fieldError = (key: keyof ApplicantDraft) =>
    error?.field === key ? { error: error.message } : {};

  const submit = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    if (saving) return;
    const payload = applicantPayload({ ...draft, job_posting_id: jobPostingId });
    if ('error' in payload) {
      setError({ message: payload.error, field: payload.field });
      window.requestAnimationFrame(() => focusFirstInvalid(formRef.current, { ariaOnly: true }));
      return;
    }
    setSaving(true);
    setError(null);
    try {
      const created = await createEntity('JobApplication', payload.body);
      invalidateErpResources('entity:JobApplication:');
      const createdId = typeof created.id === 'string' ? created.id : undefined;
      const recordPath = createdId ? applicationLink(createdId) : recruitmentPath('applications');
      toast.push(`${payload.body['candidate_name']} added to the pipeline as applied`, 'success', {
        label: 'Open',
        onClick: () => void navigate(recordPath),
      });
      onClose(createdId);
    } catch (failure) {
      setError({
        message: errorText(failure, 'The application did not save. Try again.'),
        field: null,
      });
      setSaving(false);
    }
  };

  const noOpenings = openings.data !== undefined && openings.data.length === 0;
  const openingsPending = openings.loading && !openings.data;

  return (
    <Sheet
      open
      onClose={close}
      title="Create applicant"
      subtitle={
        handoff.source
          ? `Files ${handoff.source} as a new application.`
          : 'Files this résumé as a new application.'
      }
      footer={
        <>
          <Btn variant="quiet" onClick={close} disabled={saving}>
            Cancel
          </Btn>
          <Btn variant="primary" type="submit" form={formId} loading={saving} disabled={noOpenings}>
            Create applicant
          </Btn>
        </>
      }
    >
      <form
        ref={formRef}
        id={formId}
        noValidate
        className="flex flex-col gap-3"
        onSubmit={(event) => void submit(event)}
      >
        {error && error.field === null && <ErpFormError>{error.message}</ErpFormError>}
        <Field label="Candidate" required {...fieldError('candidate_name')}>
          <TextInput
            placeholder="Maria Lopez"
            required
            autoComplete="off"
            value={draft.candidate_name}
            onChange={(event) => set('candidate_name')(event.currentTarget.value)}
          />
        </Field>
        <Field label="Email" required {...fieldError('candidate_email')}>
          <TextInput
            placeholder="maria@example.com"
            required
            type="email"
            inputMode="email"
            autoComplete="off"
            spellCheck={false}
            value={draft.candidate_email}
            onChange={(event) => set('candidate_email')(event.currentTarget.value)}
          />
        </Field>
        <Field
          label="Opening"
          required
          {...(openingsError
            ? { error: openingsError }
            : error?.field === 'job_posting_id'
              ? { error: error.message }
              : { hint: 'Only an open posting takes applications.' })}
        >
          <select
            ref={openingRef}
            required
            className={INPUT_CLS}
            value={jobPostingId}
            disabled={openingsPending}
            onChange={(event) => set('job_posting_id')(event.currentTarget.value)}
          >
            <option value="">{openingsPending ? 'Loading openings…' : 'Choose an opening'}</option>
            {(openings.data ?? []).map((opening) => (
              <option key={opening.id} value={opening.id}>
                {opening.label}
              </option>
            ))}
          </select>
        </Field>
        {openingsError && (
          <Btn
            size="xs"
            className="self-start"
            icon={<RefreshCwIcon className="size-3.5" />}
            loading={openings.loading}
            onClick={openings.reload}
          >
            Reload openings
          </Btn>
        )}
        {noOpenings && (
          <p className={cn(chromeText.xs, 'text-ink2')}>
            No opening is taking applications.{' '}
            <Link
              className="font-semibold text-[var(--eh-ink)] underline-offset-2 hover:underline"
              to={`${recruitmentPath('openings')}?status=draft`}
            >
              Open a job posting
            </Link>{' '}
            first.
          </p>
        )}
        <Field label="Applied">
          <TextInput
            type="date"
            value={draft.applied_date}
            onChange={(event) => set('applied_date')(event.currentTarget.value)}
          />
        </Field>
        <Field
          label="Résumé link"
          {...(error?.field === 'resume_url'
            ? { error: error.message }
            : {
                hint:
                  links.length > 0
                    ? 'Optional. Suggestions come from the résumé’s links.'
                    : 'Optional.',
              })}
        >
          <TextInput
            type="url"
            inputMode="url"
            autoComplete="off"
            placeholder="https://"
            list={links.length > 0 ? linksId : undefined}
            value={draft.resume_url}
            onChange={(event) => set('resume_url')(event.currentTarget.value)}
          />
        </Field>
        {links.length > 0 && (
          <datalist id={linksId}>
            {links.map((link) => (
              <option key={link} value={link} />
            ))}
          </datalist>
        )}
        <Field label="Notes" hint="A digest of the parsed résumé; edit freely.">
          <TextArea
            placeholder="Referred by a colleague. Can work weekends."
            rows={12}
            value={draft.description}
            onChange={(event) => set('description')(event.currentTarget.value)}
          />
        </Field>
      </form>
      {prompt}
    </Sheet>
  );
}
