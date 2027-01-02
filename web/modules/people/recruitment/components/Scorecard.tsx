import { useEffect, useRef, useState, type FormEvent } from 'react';
import { PlusIcon, SaveIcon, StarIcon, XIcon } from 'lucide-react';
import {
  Btn,
  chromeText,
  cn,
  focusRing,
  RADIUS_CTRL,
  TextInput,
  useToast,
} from '@linearbits/sdk/ui';
import { formatCount, formatDecimal } from '@erp/kit/format';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import { ErpFormError } from '@erp/components/ErpFormError';
import { ErpStack } from '@erp/components/PageKit';
import { Segments, type SegmentOption } from '@erp/components/Segments';
import { updateInterviewScorecard, type InterviewSession } from '../lib/data';
import { errorText } from '../lib/links';
import {
  addCriterion,
  defaultRubric,
  MAX_SCORE,
  RECOMMENDATIONS,
  recommendationOf,
  removeCriterion,
  scorecardChanged,
  setComment,
  setScore,
  summarizeRubric,
  type Recommendation,
  type RubricCriterion,
} from '../lib/scorecard';

const newId = () =>
  typeof crypto !== 'undefined' && 'randomUUID' in crypto
    ? crypto.randomUUID()
    : `c${Date.now().toString(36)}${Math.random().toString(36).slice(2, 6)}`;

const SCORES = Array.from({ length: MAX_SCORE }, (_, i) => i + 1);

const RECOMMENDATION_OPTIONS: readonly SegmentOption<Recommendation>[] = [
  { value: '', label: 'Undecided' },
  ...RECOMMENDATIONS.map((r) => ({ value: r.value, label: r.label, tone: r.tone })),
];

function Criterion({
  criterion,
  editable,
  onScore,
  onComment,
  onRemove,
}: {
  readonly criterion: RubricCriterion;
  readonly editable: boolean;
  readonly onScore: (score: number) => void;
  readonly onComment: (comment: string) => void;
  readonly onRemove: () => void;
}) {
  return (
    <li className="flex flex-col gap-1.5 border-b border-edge py-2 last:border-b-0">
      <div className="flex min-w-0 items-center gap-2">
        <span className={cn(chromeText.sm, 'min-w-0 flex-1 truncate font-medium text-ink')}>
          {criterion.label}
        </span>
        <span role="group" aria-label={`Score for ${criterion.label}`} className="flex gap-0.5">
          {SCORES.map((score) => {
            const lit = criterion.score >= score;
            return (
              <button
                tabIndex={!editable ? -1 : 0}
                key={score}
                type="button"
                disabled={!editable}
                aria-pressed={criterion.score === score}
                aria-label={`${criterion.label}: ${score} of ${MAX_SCORE}`}
                title={`${score} of ${MAX_SCORE}`}
                onClick={() => onScore(score)}
                className={cn(
                  focusRing,
                  RADIUS_CTRL,
                  'grid size-6 place-items-center transition-colors motion-reduce:transition-none disabled:cursor-default',
                  lit ? 'text-[var(--eh-ink)]' : 'text-ink3',
                  editable && 'hover:bg-[var(--eh-soft)]',
                )}
              >
                <StarIcon aria-hidden="true" className={cn('size-3.5', lit && 'fill-current')} />
              </button>
            );
          })}
        </span>
        <span className={cn(chromeText.xs, 'erp-num w-8 text-ink3')}>
          {criterion.score > 0 ? `${criterion.score}/${MAX_SCORE}` : '—'}
        </span>
        {editable && (
          <button
            tabIndex={0}
            type="button"
            aria-label={`Remove ${criterion.label}`}
            onClick={onRemove}
            className={cn(
              focusRing,
              RADIUS_CTRL,
              'grid size-6 place-items-center text-ink3 hover:bg-panel2 hover:text-ink',
            )}
          >
            <XIcon aria-hidden="true" className="size-3.5" />
          </button>
        )}
      </div>
      {editable ? (
        <TextInput
          aria-label={`Comment on ${criterion.label}`}
          placeholder="Evidence for the score (optional)"
          value={criterion.comment}
          maxLength={500}
          onChange={(e) => onComment(e.target.value)}
        />
      ) : (
        criterion.comment && (
          <p className={cn(chromeText.xs, 'whitespace-pre-wrap text-ink2')}>{criterion.comment}</p>
        )
      )}
    </li>
  );
}

/**
 * The interviewer's private scorecard (linear-erp `InterviewerRail` rubric):
 * each criterion scored 1–5 with its evidence, and an overall recommendation.
 * Never shown to the candidate. Key it by `scorecardRevision(session)` so a
 * saved card resets it while a notes or canvas save keeps unsaved scores.
 */
export function Scorecard({
  session,
  editable,
  onDirtyChange,
}: {
  readonly session: InterviewSession;
  readonly editable: boolean;
  /** Told whether the card holds unsaved edits (false again once it saves or unmounts). */
  readonly onDirtyChange?: ((dirty: boolean) => void) | undefined;
}) {
  const toast = useToast();
  const newCriterion = useRef<HTMLInputElement>(null);
  // What the card opened with or last saved: the stored card, or the default criteria on a fresh room.
  const [baseline, setBaseline] = useState(() => ({
    rubric:
      session.rubric.length > 0 || !editable
        ? session.rubric
        : (defaultRubric(newId) as readonly RubricCriterion[]),
    recommendation: recommendationOf(session.recommendation),
  }));
  const [rubric, setRubric] = useState<readonly RubricCriterion[]>(baseline.rubric);
  const [recommendation, setRecommendation] = useState<Recommendation>(baseline.recommendation);
  const [label, setLabel] = useState('');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const summary = summarizeRubric(rubric);
  const dirty = scorecardChanged(baseline, { rubric, recommendation });

  useEffect(() => {
    onDirtyChange?.(dirty);
  }, [dirty, onDirtyChange]);
  useEffect(() => () => onDirtyChange?.(false), [onDirtyChange]);

  const add = (event: FormEvent) => {
    event.preventDefault();
    if (busy || !label.trim()) return;
    setRubric((current) => addCriterion(current, label, newId()));
    setLabel('');
  };

  const save = async () => {
    setBusy(true);
    setError(null);
    try {
      await updateInterviewScorecard(session.id, rubric, recommendation);
      setBaseline({ rubric, recommendation });
      invalidateErpResources('recruitment:interviews:');
      toast.push('Scorecard saved', 'success');
    } catch (err) {
      setError(errorText(err, 'The scorecard did not save.'));
    } finally {
      setBusy(false);
    }
  };

  return (
    <ErpStack as="section" tight aria-label="Scorecard">
      <div className="flex items-baseline gap-2">
        <h3 className={cn(chromeText.xs, 'flex-1 font-semibold text-ink3 uppercase')}>Scorecard</h3>
        <span className={cn(chromeText.sm, 'erp-num font-semibold text-[var(--eh-ink)]')}>
          {summary.average === null
            ? 'Not scored'
            : `${formatDecimal(summary.average, 1)} / ${MAX_SCORE}`}
        </span>
        <span className={cn(chromeText.xs, 'erp-num text-ink3')}>
          {`${formatCount(summary.scored)} of ${formatCount(summary.total)} scored`}
        </span>
      </div>
      {error && <ErpFormError>{error}</ErpFormError>}
      {rubric.length === 0 ? (
        <p className={cn(chromeText.sm, 'text-ink3')}>No scorecard filled in for this room.</p>
      ) : (
        <ul className="flex flex-col rounded-[var(--radius)] border border-edge bg-panel px-2.5">
          {rubric.map((criterion) => (
            <Criterion
              key={criterion.id}
              criterion={criterion}
              editable={editable && !busy}
              onScore={(score) => setRubric((current) => setScore(current, criterion.id, score))}
              onComment={(comment) =>
                setRubric((current) => setComment(current, criterion.id, comment))
              }
              onRemove={() => {
                setRubric((current) => removeCriterion(current, criterion.id));
                newCriterion.current?.focus();
              }}
            />
          ))}
        </ul>
      )}
      {editable && (
        <form onSubmit={add} className="flex gap-1.5">
          <TextInput
            ref={newCriterion}
            aria-label="New criterion"
            placeholder="Add a criterion, e.g. Ownership"
            value={label}
            maxLength={80}
            disabled={busy}
            onChange={(e) => setLabel(e.target.value)}
          />
          <Btn
            type="submit"
            size="sm"
            variant="ghost"
            icon={<PlusIcon className="size-3.5" />}
            disabled={busy || !label.trim()}
          >
            Add
          </Btn>
        </form>
      )}
      <div className="flex flex-col gap-1">
        <span className={cn(chromeText.xs, 'font-medium text-ink3')}>Overall recommendation</span>
        {editable ? (
          <Segments<Recommendation>
            label="Overall recommendation"
            options={RECOMMENDATION_OPTIONS}
            value={recommendation}
            disabled={busy}
            onChange={setRecommendation}
          />
        ) : (
          <span className={cn(chromeText.sm, 'text-ink')}>
            {RECOMMENDATION_OPTIONS.find((o) => o.value === recommendation)?.label ?? 'Undecided'}
          </span>
        )}
      </div>
      {editable && (
        <div className="flex items-center justify-end gap-2">
          {dirty && <span className={cn(chromeText.xs, 'text-warn')}>Unsaved changes</span>}
          <Btn
            variant="primary"
            size="sm"
            icon={<SaveIcon className="size-3.5" />}
            loading={busy}
            disabled={!dirty}
            onClick={() => void save()}
          >
            Save scorecard
          </Btn>
        </div>
      )}
    </ErpStack>
  );
}
