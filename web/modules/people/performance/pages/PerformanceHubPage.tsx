import { useCallback, useMemo, useRef, useState } from 'react';
import { ClipboardCheckIcon, FlagIcon, TargetIcon } from 'lucide-react';
import { chromeText, cn, INPUT_CLS, useToast } from '@linearbits/sdk/ui';
import { collectPages } from '@erp/kit/collectPages';
import { localIsoDay } from '@erp/kit/days';
import type { ErpEntityField } from '@erp/kit/entity';
import { formatCount } from '@erp/kit/format';
import { callErpFunction, listEntities } from '@erp-platform/api/client';
import { invalidateErpResources, useErpResource } from '@erp-platform/api/useErpResource';
import { useErpCan } from '@erp/hooks/useErpSession';
import { useQueryParam } from '@erp/hooks/useQueryParam';
import { useRefLabels } from '@erp/hooks/useRefLabels';
import { useScreenPref } from '@erp/hooks/useScreenPref';
import { LoadFailed } from '@erp/components/CommerceBlocks';
import { ErpPage } from '@erp/components/ErpPage';
import { HubLink } from '@erp/components/HubParts';
import { ErpColumns, ErpGrid, ErpStack, ErpToolbar } from '@erp/components/PageKit';
import { RefreshButton } from '@erp/components/RefreshButton';
import { Segments } from '@erp/components/Segments';
import {
  canMoveReview,
  errorText,
  GOAL_FIELDS,
  goalsToWatch,
  REVIEW_FIELDS,
  reviewMove,
  reviewPeriods,
  reviewsInYear,
  reviewYears,
  scoreDistribution,
  summarizeGoals,
  toGoal,
  toReview,
  type Goal,
  type Review,
  type ReviewStage,
} from '../lib/performanceHub';
import { goalsPath, reviewsPath } from '../lib/paths';
import { GoalsToWatch } from '../components/GoalsToWatch';
import { PerformanceFigures } from '../components/PerformanceFigures';
import { ReviewCycle } from '../components/ReviewCycle';
import { ScoreBreakdown } from '../components/ScoreBreakdown';
import { SendBackSheet } from '../components/SendBackSheet';

const MAX_PAGES = 5;
const REFS: readonly ErpEntityField[] = [
  { key: 'employee_id', label: 'Employee', type: 'ref', refEntity: 'Employee' },
  { key: 'reviewer_id', label: 'Reviewer', type: 'ref', refEntity: 'Employee' },
];
const WITH_SIDE = 'minmax(0, 1fr) minmax(18rem, 24rem)';

function loadAll(entity: string, fields: readonly string[], sort: string) {
  return (signal: AbortSignal) =>
    collectPages((page, size) => listEntities(entity, { page, size, sort, fields, signal }), {
      maxPages: MAX_PAGES,
    });
}

/**
 * `/erp/performance` (linear-erp `PerformanceHub`): how goals stand and where
 * each review is in its cycle. Board moves run the review functions; the
 * reviewee's acknowledgement stays theirs to give.
 */
export default function PerformanceHubPage() {
  const can = useErpCan();
  const toast = useToast();
  const today = localIsoDay();
  const canReviews = can('performance_reviews:view');
  const goals = useErpResource(
    'entity:PerformanceGoal:performance-hub',
    loadAll('PerformanceGoal', GOAL_FIELDS, 'due_date'),
  );
  const reviews = useErpResource(
    canReviews ? 'entity:PerformanceReview:performance-hub' : null,
    loadAll('PerformanceReview', REVIEW_FIELDS, '-review_period_end'),
  );
  const actor = useErpResource(canReviews ? 'fn:getPerformanceReviewActor:hub' : null, (signal) =>
    callErpFunction<{ employee_id?: string }>('getPerformanceReviewActor', {}, signal),
  );
  const myEmployeeId = actor.data?.employee_id ?? '';
  const [moved, setMoved] = useState<{
    readonly base: unknown;
    readonly map: ReadonlyMap<string, ReviewStage>;
  }>({ base: null, map: new Map() });
  const movingRef = useRef<Set<string>>(new Set());
  const [movingIds, setMovingIds] = useState<ReadonlySet<string>>(() => new Set());
  const [rejecting, setRejecting] = useState<Review | null>(null);
  const [allActive, setAllActive] = useScreenPref<boolean>('all-active-goals', false);

  const goalRows = useMemo(
    () => (goals.data?.items ?? []).map(toGoal).filter((g): g is Goal => g !== null),
    [goals.data],
  );
  const reviewRows = useMemo(
    () => (reviews.data?.items ?? []).map(toReview).filter((r): r is Review => r !== null),
    [reviews.data],
  );
  const years = useMemo(() => reviewYears(reviewRows), [reviewRows]);
  const yearKeys = useMemo(() => years.map(String), [years]);
  const [period, setPeriod] = useQueryParam<string>('period', 'all', { allowed: yearKeys });
  const year = period === 'all' ? null : Number(period);
  const cycle = useMemo(() => reviewsInYear(reviewRows, year), [reviewRows, year]);
  const periods = useMemo(() => reviewPeriods(reviewRows, years), [reviewRows, years]);
  const summary = useMemo(() => summarizeGoals(goalRows, today), [goalRows, today]);
  const watch = useMemo(
    () => goalsToWatch(goalRows, today, allActive ? Infinity : undefined),
    [goalRows, today, allActive],
  );
  const scores = useMemo(() => scoreDistribution(cycle), [cycle]);

  const labelled = useMemo(() => {
    const watchedIds = new Set(watch.map((w) => w.goal.id));
    const cycleIds = new Set(cycle.map((r) => r.id));
    return [
      ...(goals.data?.items ?? []).filter((r) => watchedIds.has(String(r.id))),
      ...(reviews.data?.items ?? []).filter((r) => cycleIds.has(String(r.id))),
    ];
  }, [goals.data, reviews.data, watch, cycle]);
  const names = useRefLabels(REFS, labelled);
  const nameOf = useCallback(
    (id: string) => (id ? (names.get(id) ?? 'Employee') : 'Unassigned'),
    [names],
  );

  const emptyMoves = useMemo<ReadonlyMap<string, ReviewStage>>(() => new Map(), []);
  const overrides = moved.base === reviews.data ? moved.map : emptyMoves;
  const stageOf = useCallback(
    (review: Review): ReviewStage => overrides.get(review.id) ?? review.stage,
    [overrides],
  );
  const awaiting = cycle.filter((r) => stageOf(r) === 'submitted').length;
  const canSubmit = can('performance_reviews:edit');
  const canDecide = can('performance_reviews:approve');

  const allowed = (review: Review, to: string): boolean =>
    Boolean(actor.data && !actor.error) &&
    !movingIds.has(review.id) &&
    canMoveReview(review, stageOf(review), to as ReviewStage, myEmployeeId, {
      edit: canSubmit,
      approve: canDecide,
    });

  const setStage = (review: Review, stage: ReviewStage | null) => {
    const base = reviews.data;
    setMoved((current) => {
      const map = new Map(current.base === base ? current.map : undefined);
      if (stage) map.set(review.id, stage);
      else map.delete(review.id);
      return { base, map };
    });
  };

  const move = async (review: Review, to: string) => {
    if (movingRef.current.has(review.id) || !allowed(review, to)) return;
    const step = reviewMove(stageOf(review), to as ReviewStage);
    if (!step) return;
    if (step.needsReason) {
      setRejecting(review);
      return;
    }
    movingRef.current.add(review.id);
    setMovingIds(new Set(movingRef.current));
    setStage(review, to as ReviewStage);
    try {
      await callErpFunction(step.fn, { id: review.id });
      invalidateErpResources('entity:PerformanceReview:');
      toast.push(
        to === 'approved'
          ? `Review of ${nameOf(review.employeeId)} approved`
          : `Review of ${nameOf(review.employeeId)} submitted for approval`,
        'success',
      );
    } catch (err) {
      setStage(review, null);
      toast.push(errorText(err, 'That step did not save.'), 'error');
    } finally {
      movingRef.current.delete(review.id);
      setMovingIds(new Set(movingRef.current));
    }
  };

  const sentBack = (review: Review) => {
    setStage(review, 'draft');
    invalidateErpResources('entity:PerformanceReview:');
    toast.push(`Review of ${nameOf(review.employeeId)} sent back to its reviewer`, 'success');
    setRejecting(null);
  };

  const setYear = (value: string) => {
    if (value !== period) setPeriod(value, { push: true });
  };

  const reload = () => {
    goals.reload();
    reviews.reload();
    if (canReviews) actor.reload();
  };
  const truncated = goals.data?.truncated || reviews.data?.truncated;
  const refreshing = goals.loading || reviews.loading;
  const goalsFailed = Boolean(goals.error && !goals.data);
  const reviewsFailed = Boolean(reviews.error && !reviews.data);
  const showScores = canReviews && !reviewsFailed;
  const staleError = (goals.data && goals.error) || (reviews.data && reviews.error) || null;

  const goalsPanel = (
    <GoalsToWatch
      loaded={Boolean(goals.data)}
      failed={goalsFailed}
      error={goals.error}
      onRetry={goals.reload}
      summary={summary}
      watch={watch}
      nameOf={nameOf}
      canCreate={can('performance_goals:create')}
      showAll={allActive}
      onShowAll={setAllActive}
    />
  );

  return (
    <ErpPage
      size="large"
      icon={TargetIcon}
      eyebrow="Performance"
      title="Performance hub"
      description="How goals stand against their due dates and where every review is in its cycle."
      actions={
        <RefreshButton
          loading={refreshing}
          onClick={reload}
          updatedAt={canReviews ? [goals.updatedAt, reviews.updatedAt] : goals.updatedAt}
        />
      }
    >
      <ErpStack>
        {canReviews && periods.length > 1 && (
          <ErpToolbar
            label="Review filters"
            print="params"
            start={
              periods.length > 5 ? (
                <select
                  aria-label="Review period"
                  className={cn(INPUT_CLS, 'erp-select w-auto')}
                  value={period}
                  onChange={(event) => setYear(event.target.value)}
                >
                  {periods.map(({ value, label, count }) => (
                    <option key={value} value={value}>
                      {label} ({count})
                    </option>
                  ))}
                </select>
              ) : (
                <Segments
                  label="Review period"
                  value={period}
                  onChange={setYear}
                  options={periods}
                />
              )
            }
          />
        )}
        {actor.error && !actor.data && !reviewsFailed && (
          <LoadFailed
            quiet
            what="which reviews are yours"
            error={actor.error}
            onRetry={actor.reload}
          />
        )}
        {staleError && (
          <LoadFailed quiet what="the latest figures" error={staleError} onRetry={reload} />
        )}

        <PerformanceFigures
          goals={goals.data ? summary : null}
          goalsFailed={goalsFailed}
          reviews={reviews.data ? { awaiting, scores } : null}
          showReviews={showScores}
          year={year}
          busy={refreshing}
        />
        {truncated && (
          <p role="status" className={cn(chromeText.xs, 'text-warn')}>
            Figures cover the first {formatCount(MAX_PAGES * 200)} goals and reviews read.
          </p>
        )}

        <ErpGrid as="nav" label="Performance screens" min="18rem" fit>
          <HubLink
            to={goalsPath}
            icon={FlagIcon}
            title="Goals"
            hint="Targets per employee, from draft to done"
            meta={goals.data ? formatCount(summary.total) : undefined}
          />
          {canReviews && (
            <HubLink
              to={reviewsPath}
              icon={ClipboardCheckIcon}
              title="Reviews"
              hint="Every review, rated 1 to 5"
              meta={reviews.data ? formatCount(reviewRows.length) : undefined}
            />
          )}
        </ErpGrid>

        {showScores ? (
          <ErpColumns template={WITH_SIDE}>
            {goalsPanel}
            <ScoreBreakdown scores={scores} year={year} loaded={Boolean(reviews.data)} />
          </ErpColumns>
        ) : (
          goalsPanel
        )}

        {canReviews && (
          <ReviewCycle
            reviews={cycle}
            stageOf={stageOf}
            onMove={move}
            canMove={allowed}
            nameOf={nameOf}
            canCreate={can('performance_reviews:create')}
            loading={reviews.loading && !reviews.data}
            failed={reviewsFailed}
            error={reviews.error}
            onRetry={reviews.reload}
          />
        )}
      </ErpStack>

      <SendBackSheet
        review={rejecting}
        subtitle={rejecting ? nameOf(rejecting.employeeId) : undefined}
        onClose={() => setRejecting(null)}
        onSent={sentBack}
      />
    </ErpPage>
  );
}
