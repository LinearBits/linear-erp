import { useId, useState, type FormEvent } from 'react';
import { ShieldCheckIcon } from 'lucide-react';
import {
  Btn,
  Chip,
  chromeText,
  cn,
  Field,
  INPUT_CLS,
  Skeleton,
  useToast,
} from '@linearbits/sdk/ui';
import { formatDateTime } from '@erp/kit/format';
import type { ErpRecord } from '@erp/kit/entity';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { useErpCan } from '@erp/hooks/useErpSession';
import { useEdited } from '@erp/hooks/useEdited';
import { ErpFormError } from '@erp/components/ErpFormError';
import { LoadFailed } from '@erp/components/HubParts';
import { ErpSection } from '@erp/components/PageKit';
import { isErased } from '@erp/components/PersonPrivacy';
import { Segments } from '@erp/components/Segments';
import { Sheet, SheetCancel } from '@erp/components/Sheet';
import {
  CONSENT_SOURCES,
  consentGiven,
  consentsKey,
  CONSENTS,
  fetchConsents,
  recordConsent,
  sourceLabel,
  type ConsentAnswer,
  type ConsentKind,
} from '../lib/consent';

const ANSWERS = [
  { value: 'yes', label: 'They agreed' },
  { value: 'no', label: 'They said no' },
] as const;

function answerText(answer: ConsentAnswer): string {
  return [
    formatDateTime(answer.recorded_at),
    sourceLabel(answer.source),
    answer.recorded_by ? `recorded by ${answer.recorded_by}` : '',
  ]
    .filter(Boolean)
    .join(' · ');
}

/** What the customer agreed to, when and how, with a way to record a new answer. */
export function ConsentSection({
  customerId,
  record,
}: {
  readonly customerId: string;
  readonly record: ErpRecord;
}) {
  const can = useErpCan();
  const [asking, setAsking] = useState(false);
  const [showAll, setShowAll] = useState(false);
  const answers = useErpResource(consentsKey(customerId), (signal) =>
    fetchConsents(customerId, signal),
  );
  const list = answers.data ?? [];
  const canRecord = can('customers:edit') && !isErased(record) && !record['merged_into_id'];

  return (
    <ErpSection
      id="consent"
      title="Consent"
      icon={ShieldCheckIcon}
      padded
      actions={
        canRecord ? (
          <Btn size="xs" onClick={() => setAsking(true)}>
            Record an answer
          </Btn>
        ) : undefined
      }
    >
      <ul className="m-0 flex list-none flex-col gap-2 p-0" aria-label="What they agreed to">
        {CONSENTS.map(({ kind, field, label }) => {
          const last = list.find((a) => a.kind === kind);
          const given = consentGiven(record, field);
          return (
            <li key={kind} className="flex flex-wrap items-baseline justify-between gap-x-3">
              <span className={cn(chromeText.sm, 'text-ink')}>{label}</span>
              <Chip tone={given ? 'good' : 'muted'} icon={null}>
                {given ? 'Agreed' : last ? 'Said no' : 'Not asked'}
              </Chip>
              <span className={cn(chromeText.xs, 'w-full text-ink3')}>
                {last && last.granted === given
                  ? answerText(last)
                  : answers.loading && !answers.data
                    ? 'Loading when they answered…'
                    : given
                      ? 'Recorded before answers were dated.'
                      : ''}
              </span>
            </li>
          );
        })}
      </ul>
      {answers.error ? (
        <LoadFailed
          bare
          title="Could not load when they answered."
          error={answers.error}
          onRetry={answers.reload}
        />
      ) : answers.loading && !answers.data ? (
        <Skeleton className="h-4 w-40" />
      ) : (
        list.length > 1 && (
          <>
            <Btn
              size="xs"
              variant="quiet"
              aria-expanded={showAll}
              onClick={() => setShowAll((v) => !v)}
            >
              {showAll ? 'Hide earlier answers' : 'Show every answer'}
            </Btn>
            {showAll && (
              <ul
                aria-label="Every answer"
                className={cn(chromeText.xs, 'm-0 flex list-none flex-col gap-1 p-0 text-ink2')}
              >
                {list.map((answer) => (
                  <li key={`${answer.kind}:${answer.recorded_at}`}>
                    {CONSENTS.find((c) => c.kind === answer.kind)?.label}:{' '}
                    {answer.granted ? 'agreed' : 'said no'} · {answerText(answer)}
                  </li>
                ))}
              </ul>
            )}
          </>
        )
      )}
      {asking && (
        <ConsentSheet customerId={customerId} record={record} onClose={() => setAsking(false)} />
      )}
    </ErpSection>
  );
}

function ConsentSheet({
  customerId,
  record,
  onClose,
}: {
  readonly customerId: string;
  readonly record: ErpRecord;
  readonly onClose: () => void;
}) {
  const toast = useToast();
  const formId = useId();
  const [kind, setKind] = useState<ConsentKind>('marketing');
  const [answer, setAnswer] = useState<'yes' | 'no'>(
    consentGiven(record, 'consent_marketing') ? 'no' : 'yes',
  );
  const [source, setSource] = useState<string>(CONSENT_SOURCES[0].value);
  const dirty = useEdited(kind, answer, source);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const submit = async (event: FormEvent) => {
    event.preventDefault();
    setBusy(true);
    setError(null);
    try {
      await recordConsent({ customerId, kind, granted: answer === 'yes', source });
      toast.push('Their answer is recorded', 'success');
      onClose();
    } catch (err) {
      setError(err instanceof Error && err.message ? err.message : 'The answer was not recorded.');
    } finally {
      setBusy(false);
    }
  };

  return (
    <Sheet
      open
      onClose={onClose}
      dirty={dirty}
      busy={busy}
      title="Record an answer"
      subtitle="Kept with today’s date and your name."
      footer={
        <>
          <SheetCancel />
          <Btn type="submit" form={formId} variant="primary" loading={busy}>
            Record
          </Btn>
        </>
      }
    >
      <form
        id={formId}
        inert={busy}
        onSubmit={(e) => void submit(e)}
        className="flex flex-col gap-3"
      >
        {error && <ErpFormError>{error}</ErpFormError>}
        <Field label="About" hint={CONSENTS.find((c) => c.kind === kind)?.hint}>
          <select
            className={cn(INPUT_CLS, 'erp-select')}
            value={kind}
            onChange={(e) => setKind(e.target.value as ConsentKind)}
          >
            {CONSENTS.map((c) => (
              <option key={c.kind} value={c.kind}>
                {c.label}
              </option>
            ))}
          </select>
        </Field>
        <Segments label="Their answer" options={ANSWERS} value={answer} onChange={setAnswer} />
        <Field label="How they answered">
          <select
            className={cn(INPUT_CLS, 'erp-select')}
            value={source}
            onChange={(e) => setSource(e.target.value)}
          >
            {CONSENT_SOURCES.map((s) => (
              <option key={s.value} value={s.value}>
                {s.label}
              </option>
            ))}
          </select>
        </Field>
      </form>
    </Sheet>
  );
}
