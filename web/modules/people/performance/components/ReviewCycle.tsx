import { useMemo, useState } from 'react';
import { Link, useNavigate } from 'react-router-dom';
import { ClipboardCheckIcon, Columns3Icon, ListIcon, StarIcon } from 'lucide-react';
import { chromeText, cn, EmptyState, focusRing, INPUT_CLS } from '@linearbits/sdk/ui';
import { dayRangeLabel } from '@erp/kit/days';
import { sortRowsBy } from '@erp/kit/sort';
import { useScreenPref, useViewMode } from '@erp/hooks/useScreenPref';
import { ButtonLink } from '@erp/components/ButtonLink';
import { StatusChip } from '@erp/components/CommerceBlocks';
import { DataTable, type DataTableColumn } from '@erp/components/DataTable';
import { ErpBoard, type ErpBoardColumn } from '@erp/components/ErpBoard';
import { LoadFailed, NoMatches, SearchField } from '@erp/components/HubParts';
import { ErpSection, ViewToggle, type ViewToggleOption } from '@erp/components/PageKit';
import { useListCursor } from '@erp/components/pageKeys';
import { Timestamp } from '@erp/components/Timestamp';
import {
  DEFAULT_REVIEW_SORT,
  REVIEW_SORTS,
  REVIEW_STAGES,
  reviewSortReaders,
  scoreOutOf5,
  type Review,
  type ReviewStage,
} from '../lib/performanceHub';
import { reviewLink, reviewsPath } from '../lib/paths';

type CycleView = 'board' | 'list';

const VIEWS: readonly ViewToggleOption<CycleView>[] = [
  { value: 'board', label: 'Board', icon: Columns3Icon },
  { value: 'list', label: 'List', icon: ListIcon },
];
const VIEW_IDS = VIEWS.map((v) => v.value);

const COLUMNS: readonly ErpBoardColumn[] = REVIEW_STAGES.map((stage) => ({
  id: stage.id,
  title: stage.title,
  tone: stage.tone,
  meta: stage.id === 'approved' ? 'The reviewee acknowledges it' : undefined,
}));

const STAGE_OPTION = new Map(
  REVIEW_STAGES.map((stage) => [
    stage.id,
    { value: stage.id, label: stage.title, tone: stage.tone },
  ]),
);

function periodLabel(review: Review): string {
  return review.start && review.end ? dayRangeLabel(review.start, review.end) : 'No period';
}

function scoreLabel(review: Review): string {
  return review.score === null ? 'Not scored' : scoreOutOf5(review.score);
}

/**
 * Where each review of the chosen period stands, as a board whose cards move
 * through the review functions or as a sortable list (`j`/`k` and Enter open a
 * review). The view and the list's sort are kept per screen.
 */
export function ReviewCycle({
  reviews,
  stageOf,
  onMove,
  canMove,
  nameOf,
  canCreate,
  loading,
  failed,
  error,
  onRetry,
}: {
  readonly reviews: readonly Review[];
  readonly stageOf: (review: Review) => ReviewStage;
  readonly onMove: (review: Review, to: string) => Promise<void>;
  readonly canMove: (review: Review, to: string) => boolean;
  readonly nameOf: (id: string) => string;
  readonly canCreate: boolean;
  readonly loading: boolean;
  /** The reviews could not be read at all. */
  readonly failed: boolean;
  readonly error: string | null | undefined;
  readonly onRetry: () => void;
}) {
  const navigate = useNavigate();
  const [search, setSearch] = useState('');
  const [filter, setFilter] = useState('');
  const [view, setView] = useViewMode<CycleView>(VIEW_IDS, 'board', 'review-view');
  const [sort, setSort] = useScreenPref<string>('review-sort', DEFAULT_REVIEW_SORT, {
    allowed: REVIEW_SORTS,
  });
  const visible = useMemo(() => {
    const query = search.trim().toLowerCase();
    return reviews.filter((review) => {
      if (filter === 'unscored' && review.score !== null) return false;
      if (filter === 'actionable' && !REVIEW_STAGES.some(({ id }) => canMove(review, id)))
        return false;
      return (
        !query ||
        [nameOf(review.employeeId), nameOf(review.reviewerId), review.name].some((text) =>
          text.toLowerCase().includes(query),
        )
      );
    });
  }, [reviews, filter, search, nameOf, canMove]);
  const listed = useMemo(
    () =>
      view === 'list' ? sortRowsBy(visible, sort, reviewSortReaders(nameOf, stageOf)) : visible,
    [view, visible, sort, nameOf, stageOf],
  );
  const openReview = (review: Review) => void navigate(reviewLink(review.id));
  const { activeKey } = useListCursor(listed, (review) => review.id, {
    onOpen: openReview,
    enabled: view === 'list' && !failed && !loading && listed.length > 0,
  });
  const boardShown = view === 'board' && !failed && (loading || visible.length > 0);
  const empty = {
    icon: <ClipboardCheckIcon />,
    title: 'No reviews',
    hint: 'A review shows here from its draft through approval and acknowledgement.',
    action: canCreate ? (
      <ButtonLink to={`${reviewsPath}?new=1`} variant="ghost">
        New review
      </ButtonLink>
    ) : undefined,
  };

  const columns: DataTableColumn<Review>[] = [
    {
      key: 'employee',
      header: 'Employee',
      sortable: true,
      render: (review) => (
        <Link
          to={reviewLink(review.id)}
          className={cn(focusRing, 'truncate font-medium text-ink hover:underline')}
        >
          {nameOf(review.employeeId)}
        </Link>
      ),
    },
    { key: 'period', header: 'Period', sortable: true, render: periodLabel },
    {
      key: 'reviewer',
      header: 'Reviewer',
      sortable: true,
      render: (review) => nameOf(review.reviewerId),
    },
    {
      key: 'score',
      header: 'Score',
      align: 'right',
      sortable: true,
      render: (review) => (review.score === null ? '—' : scoreOutOf5(review.score)),
    },
    {
      key: 'stage',
      header: 'Stage',
      sortable: true,
      render: (review) => {
        const option = STAGE_OPTION.get(stageOf(review));
        return option ? <StatusChip option={option} /> : null;
      },
    },
    {
      key: 'updated',
      header: 'Last change',
      sortable: true,
      render: (review) =>
        review.updatedAt ? <Timestamp value={review.updatedAt} show="relative" /> : '—',
    },
  ];

  return (
    <ErpSection
      title="Review cycle"
      icon={ClipboardCheckIcon}
      landmark
      count={loading || failed ? undefined : visible.length}
      resetKeys={[reviews, view, search, filter]}
      description={
        boardShown
          ? 'Drag a card or use its menu: a reviewer submits a scored draft, an approver approves or sends it back with a reason.'
          : undefined
      }
      actions={
        <>
          {!failed && reviews.length > 0 && (
            <>
              <SearchField
                label="Find a review"
                value={search}
                onChange={setSearch}
                onClear={() => setSearch('')}
                placeholder="Employee, reviewer or title"
                className="w-full sm:w-56"
              />
              <select
                aria-label="Review queue"
                value={filter}
                onChange={(event) => setFilter(event.target.value)}
                className={cn(INPUT_CLS, 'erp-select w-auto')}
              >
                <option value="">All reviews</option>
                <option value="actionable">I can act on</option>
                <option value="unscored">Needs a score</option>
              </select>
            </>
          )}
          <ViewToggle label="Review cycle layout" options={VIEWS} value={view} onChange={setView} />
        </>
      }
      padded={view === 'board' || failed}
    >
      {failed ? (
        <LoadFailed bare title="Reviews could not load" error={error} onRetry={onRetry} />
      ) : !loading && reviews.length > 0 && visible.length === 0 ? (
        <NoMatches
          bare
          title="No matching reviews"
          hint="Try another employee, reviewer or queue."
          clearLabel="Clear filters"
          onClear={() => {
            setSearch('');
            setFilter('');
          }}
        />
      ) : view === 'list' ? (
        <DataTable
          label="Reviews in the cycle"
          columns={columns}
          rows={listed}
          rowKey={(review) => review.id}
          loading={loading}
          sort={sort}
          onSort={(next) => setSort(next ?? DEFAULT_REVIEW_SORT)}
          onRowActivate={openReview}
          activeKey={activeKey}
          empty={empty}
        />
      ) : !boardShown ? (
        <EmptyState {...empty} />
      ) : (
        <ErpBoard<Review>
          label="Reviews by stage"
          columns={COLUMNS}
          items={visible}
          itemKey={(r) => r.id}
          columnOf={stageOf}
          loading={loading}
          onMove={onMove}
          canMove={canMove}
          emptyColumn="No reviews"
          renderCard={(review) => (
            <div className="flex min-w-0 flex-col gap-0.5">
              <Link
                to={reviewLink(review.id)}
                className={cn(
                  chromeText.sm,
                  focusRing,
                  'truncate font-medium text-ink hover:underline',
                )}
              >
                {nameOf(review.employeeId)}
              </Link>
              <span className={cn(chromeText.xs, 'truncate text-ink3')}>
                {`${periodLabel(review)} · by ${nameOf(review.reviewerId)}`}
              </span>
              <span className={cn(chromeText.xs, 'flex items-center gap-1 text-ink2')}>
                <StarIcon aria-hidden="true" className="size-3 text-[var(--eh-ink)]" />
                {scoreLabel(review)}
              </span>
            </div>
          )}
        />
      )}
    </ErpSection>
  );
}
