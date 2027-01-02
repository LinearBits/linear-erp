import { useEffect, useId, useMemo, useRef, useState, type FormEvent } from 'react';
import { Link, useNavigate } from 'react-router-dom';
import { RefreshCwIcon } from 'lucide-react';
import {
  Btn,
  chromeText,
  cn,
  DialogShortcutHint,
  DialogStepFooter,
  DialogStepTabs,
  dialogTabPanelProps,
  Field,
  INPUT_CLS,
  QuickFillChips,
  TextArea,
  TextInput,
  useDialogTabs,
  useToast,
  type DialogStepTabItem,
} from '@linearbits/sdk/ui';
import type { ApplicantHandoff } from '@/lib/resume/applicantHandoff';
import { localIsoDay } from '@erp/kit/days';
import { collectPages } from '@erp/kit/collectPages';
import { matchTerms } from '@erp/kit/termSearch';
import { useErpCan } from '@erp/hooks/useErpSession';
import { useReviewResource } from '@erp/components/useReviewResource';
import { SearchField } from '@erp/components/HubParts';
import { createEntity, listEntities } from '@erp-platform/api/client';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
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
  const result = await collectPages(
    (page, size) =>
      listEntities('JobPosting', {
        page,
        filter: { status: 'active' },
        sort: 'name',
        size,
        fields: ['id', 'name', 'department', 'location'],
        signal,
      }),
    { size: 100, maxPages: 10 },
  );
  if (result.truncated)
    throw new Error('Only part of the opening list loaded. Refresh to try again.');
  return result.items.flatMap((record) => {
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
  const can = useErpCan();
  const canCreate = can('job_applications:create');
  const navigate = useNavigate();
  const formId = useId();
  const linksId = useId();
  const formRef = useRef<HTMLFormElement>(null);
  const openingRef = useRef<HTMLSelectElement>(null);
  const tabIds = useMemo(() => ['candidate', 'notes'] as const, []);
  const tabs = useDialogTabs(tabIds, { resetKey: handoff.source ?? 'applicant' });
  const [initial] = useState<ApplicantDraft>(() => applicantDraft(handoff, localIsoDay()));
  const [draft, setDraft] = useState<ApplicantDraft>(initial);
  const [error, setError] = useState<{
    readonly message: string;
    readonly field: keyof ApplicantDraft | null;
  } | null>(null);
  const [saving, setSaving] = useState(false);
  const submitting = useRef(false);
  const [query, setQuery] = useState('');
  const [duplicate, setDuplicate] = useState<string | null>(null);
  const openings = useReviewResource('entity:JobPosting:intake-open', loadOpenings);
  const links = resumeLinkOptions(handoff);
  const onlyOpening = openings.data?.length === 1 ? openings.data[0] : undefined;
  const jobPostingId = draft.job_posting_id || (onlyOpening?.id ?? '');
  const matches = matchTerms(query);
  const visibleOpenings = (openings.data ?? []).filter(
    (item) => item.id === jobPostingId || matches(item.label),
  );
  const dirty = (Object.keys(initial) as (keyof ApplicantDraft)[]).some(
    (key) => draft[key] !== initial[key],
  );
  const { guard, prompt } = useUnsavedChanges(dirty);
  const openingsError = openings.lastError ?? openings.error;
  const ready = canCreate && !!openings.data && !openings.loading && !openingsError;

  useEffect(() => {
    if (!openings.loading) rescueFocus(openingRef);
  }, [openings.loading]);
  const close = () => {
    if (!saving) guard(() => onClose());
  };

  const set = (key: keyof ApplicantDraft) => (value: string) => {
    if (submitting.current) return;
    setDraft((current) => ({ ...current, [key]: value }));
    if (key === 'candidate_email' || key === 'job_posting_id') setDuplicate(null);
    if (error?.field === key) setError(null);
  };
  const fieldError = (key: keyof ApplicantDraft) =>
    error?.field === key ? { error: error.message } : {};

  const submit = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    if (saving || submitting.current || !ready || duplicate !== null) return;
    const payload = applicantPayload({ ...draft, job_posting_id: jobPostingId });
    if ('error' in payload) {
      setError({ message: payload.error, field: payload.field });
      tabs.setActiveTab(payload.field === 'resume_url' ? 'notes' : 'candidate');
      window.requestAnimationFrame(() => focusFirstInvalid(formRef.current, { ariaOnly: true }));
      return;
    }
    if (!openings.data?.some((item) => item.id === jobPostingId)) {
      setError({
        field: 'job_posting_id',
        message: 'Choose an opening that is still accepting applications.',
      });
      tabs.setActiveTab('candidate');
      return;
    }
    submitting.current = true;
    setSaving(true);
    setError(null);
    try {
      if (can('job_applications:view')) {
        const existing = await listEntities('JobApplication', {
          fields: ['id'],
          filter: {
            job_posting_id: jobPostingId,
            candidate_email: { $ieq: payload.body['candidate_email'] },
            status: { $ne: 'rejected' },
          },
          size: 1,
        });
        if (existing.total > 0 || existing.items.length > 0) {
          const id = existing.items[0]?.id;
          setDuplicate(typeof id === 'string' ? id : '');
          return;
        }
      }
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
    } finally {
      submitting.current = false;
      setSaving(false);
    }
  };

  const noOpenings = openings.data !== undefined && openings.data.length === 0;
  const openingsPending = openings.loading && !openings.data;
  const candidateErr =
    Boolean(openingsError) ||
    duplicate !== null ||
    (error?.field !== null && error?.field !== 'resume_url' && error !== null);
  const notesErr = error?.field === 'resume_url';
  const candidateDone =
    (draft.candidate_name.trim() ? 1 : 0) +
    (draft.candidate_email.trim() ? 1 : 0) +
    (jobPostingId ? 1 : 0);
  const stepTabItems: readonly DialogStepTabItem<'candidate' | 'notes'>[] = [
    {
      id: 'candidate',
      label: 'Profile & Opening',
      description: candidateErr
        ? '1 error'
        : candidateDone === 3
          ? '3 required ready'
          : `${3 - candidateDone} required`,
      status: candidateErr ? 'error' : candidateDone === 3 ? 'complete' : 'pending',
    },
    {
      id: 'notes',
      label: 'Résumé & Notes',
      description: notesErr
        ? '1 error'
        : draft.resume_url.trim() || draft.description.trim()
          ? links.length > 0
            ? `${links.length} links · Notes`
            : 'Details added'
          : 'Optional',
      status: notesErr
        ? 'error'
        : draft.resume_url.trim() || draft.description.trim()
          ? 'complete'
          : 'optional',
    },
  ];
  const submitDisabled = noOpenings || !ready || duplicate !== null;

  return (
    <Sheet
      size="lg"
      open
      onClose={close}
      title="Create applicant"
      subtitle={
        handoff.source
          ? `Files ${handoff.source} as a new application.`
          : 'Files this résumé as a new application.'
      }
      scrollResetKey={tabs.activeTab}
      tabs={
        <DialogStepTabs
          idPrefix={formId}
            surface="overlay"
          aria-label="Applicant sections"
          items={stepTabItems}
          value={tabs.activeTab}
          onChange={tabs.setActiveTab}
        />
      }
      shortcutHint={null}
      footer={
        <DialogStepFooter
          stepIndex={tabs.stepIndex}
          stepCount={tabs.stepCount}
          nextStepLabel={tabs.nextTabId === 'notes' ? 'Résumé & Notes' : undefined}
          onBack={tabs.goBack}
          onNext={tabs.goNext}
          onCancel={close}
          leading={<DialogShortcutHint label="to create" />}
          formId={formId}
          submitLabel="Create applicant"
          submitDisabled={submitDisabled}
          submitting={saving}
          allowEarlySubmit={!submitDisabled}
        />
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
        {duplicate !== null && (
          <ErpFormError>
            This email already has an application for this opening.{' '}
            {duplicate && (
              <Link className="underline" to={applicationLink(duplicate)}>
                Open the application
              </Link>
            )}
          </ErpFormError>
        )}
        {tabs.activeTab === 'candidate' ? (
          <div className="flex flex-col gap-3" {...dialogTabPanelProps(formId, 'candidate')}>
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
            {(openings.data?.length ?? 0) > 1 && (
              <SearchField
                label="Find an opening"
                placeholder="Name, department or location"
                value={query}
                onChange={setQuery}
              />
            )}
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
                <option value="">
                  {openingsPending ? 'Loading openings…' : 'Choose an opening'}
                </option>
                {visibleOpenings.map((opening) => (
                  <option key={opening.id} value={opening.id}>
                    {opening.label}
                  </option>
                ))}
              </select>
            </Field>
            {query.trim() && !visibleOpenings.length && (
              <p role="status" className={cn(chromeText.xs, 'text-ink3')}>
                No opening matches this search.
              </p>
            )}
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
            <Field
              label="Applied"
              {...fieldError('applied_date')}
              quickFill={
                <QuickFillChips
                  label="Quick applied dates"
                  activeValue={draft.applied_date}
                  onPick={(value) => set('applied_date')(value)}
                  options={[0, -1, -3].map((offset) => {
                    const d = new Date();
                    d.setDate(d.getDate() + offset);
                    const iso = `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`;
                    return {
                      label: offset === 0 ? 'Today' : offset === -1 ? 'Yesterday' : '3d ago',
                      value: iso,
                    };
                  })}
                />
              }
            >
              <TextInput
                type="date"
                value={draft.applied_date}
                onChange={(event) => set('applied_date')(event.currentTarget.value)}
              />
            </Field>
          </div>
        ) : (
          <div className="flex flex-col gap-3" {...dialogTabPanelProps(formId, 'notes')}>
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
              <>
                <datalist id={linksId}>
                  {links.map((link) => (
                    <option key={link} value={link} />
                  ))}
                </datalist>
                <div className="flex flex-wrap gap-2">
                  {links.map((link) => (
                    <Btn
                      key={link}
                      type="button"
                      variant="quiet"
                      size="xs"
                      aria-pressed={draft.resume_url === link}
                      onClick={() => set('resume_url')(link)}
                    >
                      Use {link}
                    </Btn>
                  ))}
                </div>
              </>
            )}
            <Field label="Notes" hint="A digest of the parsed résumé; edit freely.">
              <TextArea
                placeholder="Referred by a colleague. Can work weekends."
                rows={12}
                value={draft.description}
                onChange={(event) => set('description')(event.currentTarget.value)}
              />
            </Field>
          </div>
        )}
      </form>
      {prompt}
    </Sheet>
  );
}
