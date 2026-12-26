import { useEffect, useRef, useState, type FormEvent } from 'react';
import { Field, INPUT_CLS, TextInput } from '@linearbits/sdk/ui';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { ErpFormError, focusFirstInvalid } from '@erp/components/ErpFormError';
import { LoadFailed } from '@erp/components/CommerceBlocks';
import { ErpStack } from '@erp/components/PageKit';
import { createInterviewSession, loadApplications, type InterviewSession } from '../lib/data';
import { errorText } from '../lib/links';
import { interviewTitleFor } from '../lib/pipeline';

/** Creates an interview room, optionally for a screening or interview stage candidate. */
export function NewInterviewForm({
  formId,
  onBusy,
  onEdited,
  onCreated,
}: {
  readonly formId: string;
  readonly onBusy: (busy: boolean) => void;
  readonly onEdited: (edited: boolean) => void;
  readonly onCreated: (session: InterviewSession) => void;
}) {
  const candidates = useErpResource('entity:JobApplication:interview-candidates', (signal) =>
    loadApplications(['screening', 'interview'], signal),
  );
  const [applicationId, setApplicationId] = useState('');
  const [title, setTitle] = useState('');
  const edited = applicationId !== '' || title.trim() !== '';
  useEffect(() => {
    onEdited(edited);
    return () => onEdited(false);
  }, [edited, onEdited]);
  const [titleError, setTitleError] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);
  const form = useRef<HTMLElement>(null);
  const pending = useRef(false);
  const picked = candidates.data?.rows.find((a) => a.id === applicationId);

  const submit = async (event: FormEvent) => {
    event.preventDefault();
    if (pending.current) return;
    const name = title.trim() || (picked ? interviewTitleFor(picked.candidate) : '');
    if (!name) {
      setTitleError('Give the interview a title, or pick the candidate it is for.');
      requestAnimationFrame(() => focusFirstInvalid(form.current));
      return;
    }
    setTitleError(null);
    setError(null);
    pending.current = true;
    onBusy(true);
    try {
      onCreated(
        await createInterviewSession({ title: name, jobApplicationId: applicationId || undefined }),
      );
    } catch (err) {
      setError(errorText(err, 'Could not create the interview.'));
    } finally {
      pending.current = false;
      onBusy(false);
    }
  };

  return (
    <ErpStack as="form" ref={form} id={formId} onSubmit={(e) => void submit(e)}>
      {error && <ErpFormError>{error}</ErpFormError>}
      <Field
        label="Candidate"
        hint="Optional. Screening and interview stage candidates are listed."
      >
        <select
          className={INPUT_CLS}
          value={applicationId}
          onChange={(e) => {
            setApplicationId(e.target.value);
            setTitleError(null);
          }}
          disabled={!candidates.data}
        >
          <option value="">
            {candidates.data
              ? 'No candidate'
              : candidates.error
                ? 'Candidates unavailable'
                : 'Loading candidates…'}
          </option>
          {(candidates.data?.rows ?? []).map((app) => (
            <option key={app.id} value={app.id}>
              {app.email ? `${app.candidate} (${app.email})` : app.candidate}
            </option>
          ))}
        </select>
      </Field>
      <Field
        label="Title"
        error={titleError}
        {...(picked ? { hint: `Leave blank for “${interviewTitleFor(picked.candidate)}”.` } : {})}
      >
        <TextInput
          value={title}
          maxLength={200}
          placeholder="e.g. Senior engineer, second round"
          onChange={(e) => {
            setTitle(e.target.value);
            setTitleError(null);
          }}
        />
      </Field>
      {candidates.error && !candidates.data && (
        <LoadFailed what="candidates" error={candidates.error} onRetry={candidates.reload} />
      )}
    </ErpStack>
  );
}
