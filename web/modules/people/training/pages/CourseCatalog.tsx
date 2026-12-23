import type { ReactNode } from 'react';
import { Link } from 'react-router-dom';
import { GraduationCapIcon } from 'lucide-react';
import { Chip, chromeText, cn, focusRing, Meter, RADIUS_CTRL } from '@linearbits/sdk/ui';
import { humanize } from '@erp/kit/entity';
import { formatCount } from '@erp/kit/format';
import { learnCourseHrefFromTrainingCode } from '@erp/kit/learnTraining';
import { StatusMix } from '@erp/components/charts/StatusMix';
import { DataTable, type DataTableColumn } from '@erp/components/DataTable';
import { ErpGrid } from '@erp/components/PageKit';
import { courseLink } from '../lib/links';
import {
  courseMeta,
  ENROLLMENT_STATUSES,
  hoursText,
  percent,
  type CourseCard,
  type CourseSort,
} from '../lib/trainingHub';
import { LearnLink } from './LearnLink';

function CourseName({
  card,
  className,
}: {
  readonly card: CourseCard;
  readonly className?: string;
}) {
  return (
    <Link
      to={courseLink(card.course.id)}
      className={cn(
        chromeText.sm,
        focusRing,
        'truncate font-semibold text-ink hover:underline',
        className,
      )}
    >
      {card.course.name}
    </Link>
  );
}

function CourseCardItem({
  card,
  owner,
  showEnrollments,
}: {
  readonly card: CourseCard;
  readonly owner: string;
  /** Enrollment figures: only for viewers who may read enrollments. */
  readonly showEnrollments: boolean;
}) {
  const { course } = card;
  const learnHref = learnCourseHrefFromTrainingCode(course.code);
  return (
    <li
      className={cn(RADIUS_CTRL, 'flex min-w-0 flex-col gap-2 border border-edge bg-panel p-2.5')}
    >
      <div className="flex min-w-0 items-start gap-2">
        <span
          aria-hidden="true"
          className={cn(
            RADIUS_CTRL,
            'grid size-8 shrink-0 place-items-center bg-[var(--eh-soft)] text-[var(--eh-ink)]',
          )}
        >
          <GraduationCapIcon className="size-4" />
        </span>
        <div className="min-w-0 flex-1">
          <CourseName card={card} className="block" />
          <span className={cn(chromeText.xs, 'block truncate text-ink3')}>
            {courseMeta(course)}
          </span>
        </div>
        {course.status !== 'active' && (
          <Chip tone="muted" icon={null} className="shrink-0">
            {humanize(course.status)}
          </Chip>
        )}
      </div>
      {showEnrollments && (
        <>
          <StatusMix
            label={`${course.name} enrollments by status`}
            parts={ENROLLMENT_STATUSES.map((s) => ({
              key: s.id,
              label: s.label,
              count: card.counts[s.id],
              tone: s.tone,
            }))}
          />
          <div className="flex items-center gap-2">
            <Meter
              value={card.completion ?? 0}
              max={1}
              height={4}
              tone="good"
              label={`${course.name}: ${percent(card.completion)} completed`}
              className="min-w-0 flex-1"
            />
            <span className={cn(chromeText.xs, 'erp-num shrink-0 font-medium text-ink2')}>
              {percent(card.completion)}
            </span>
          </div>
        </>
      )}
      <p className={cn(chromeText.xs, 'mt-auto flex flex-wrap items-center gap-x-2 text-ink3')}>
        <span>{owner ? `Owner ${owner}` : 'No owner'}</span>
        {card.overdue > 0 && (
          <span className="font-medium text-bad">{`${formatCount(card.overdue)} overdue`}</span>
        )}
        {learnHref && (
          <span className="ms-auto">
            <LearnLink href={learnHref}>Open in Linear Learn</LearnLink>
          </span>
        )}
      </p>
    </li>
  );
}

/** The catalog as cards: each course with its enrollment mix and completion. */
export function CourseCards({
  cards,
  ownerOf,
  showEnrollments,
}: {
  readonly cards: readonly CourseCard[];
  readonly ownerOf: (id: string) => string;
  readonly showEnrollments: boolean;
}) {
  return (
    <ErpGrid as="ul" min="18rem" label="Courses">
      {cards.map((card) => (
        <CourseCardItem
          key={card.course.id}
          card={card}
          owner={ownerOf(card.course.ownerId)}
          showEnrollments={showEnrollments}
        />
      ))}
    </ErpGrid>
  );
}

/** The catalog as one row per course, figures aligned for scanning. */
export function CourseTable({
  cards,
  ownerOf,
  showEnrollments,
  showStatus,
  loading,
  empty,
  sort,
  onSort,
  onOpen,
  activeKey,
}: {
  readonly cards: readonly CourseCard[];
  readonly ownerOf: (id: string) => string;
  readonly showEnrollments: boolean;
  /** Draft and retired courses are listed too. */
  readonly showStatus: boolean;
  readonly loading: boolean;
  readonly sort: CourseSort;
  readonly onSort: (next: string | undefined) => void;
  readonly onOpen: (card: CourseCard) => void;
  /** The keyboard cursor's row. */
  readonly activeKey: string | null;
  readonly empty: {
    readonly icon?: ReactNode;
    readonly title: string;
    readonly hint: string;
    readonly action?: ReactNode;
  };
}) {
  const figure = (value: string) => <span className="erp-num">{value}</span>;
  const columns: DataTableColumn<CourseCard>[] = [
    {
      key: 'course',
      header: 'Course',
      sortable: true,
      render: (card) => (
        <span className="flex min-w-0 flex-col">
          <CourseName card={card} />
          {card.course.code && (
            <span className={cn(chromeText.xs, 'truncate font-mono text-ink3')}>
              {card.course.code}
            </span>
          )}
        </span>
      ),
    },
    {
      key: 'type',
      header: 'Type',
      sortable: true,
      render: (card) => (card.course.type ? humanize(card.course.type) : '—'),
    },
    ...(showStatus
      ? [
          {
            key: 'status',
            header: 'Status',
            render: (card: CourseCard) => (
              <Chip tone={card.course.status === 'active' ? 'good' : 'muted'} icon={null}>
                {humanize(card.course.status)}
              </Chip>
            ),
          },
        ]
      : []),
    {
      key: 'hours',
      header: 'Hours',
      align: 'right',
      sortable: true,
      render: (card) => figure(card.course.hours === null ? '—' : hoursText(card.course.hours)),
    },
    {
      key: 'renewal',
      header: 'Renewal',
      sortable: true,
      render: (card) =>
        card.course.renewalMonths === null ? (
          <span className="text-ink3">None</span>
        ) : (
          `Every ${formatCount(card.course.renewalMonths)} mo`
        ),
    },
    {
      key: 'owner',
      header: 'Owner',
      render: (card) => ownerOf(card.course.ownerId) || <span className="text-ink3">—</span>,
    },
    ...(showEnrollments
      ? [
          {
            key: 'enrolled',
            header: 'Enrolled',
            align: 'right' as const,
            sortable: true,
            render: (card: CourseCard) => figure(formatCount(card.enrolled)),
          },
          {
            key: 'completion',
            header: 'Completion',
            align: 'right' as const,
            sortable: true,
            render: (card: CourseCard) => figure(percent(card.completion)),
          },
          {
            key: 'overdue',
            header: 'Overdue',
            align: 'right' as const,
            sortable: true,
            render: (card: CourseCard) => (
              <span className={cn('erp-num', card.overdue > 0 && 'font-medium text-bad')}>
                {formatCount(card.overdue)}
              </span>
            ),
          },
        ]
      : []),
  ];
  return (
    <DataTable
      label="Courses"
      columns={columns}
      rows={cards}
      rowKey={(card) => card.course.id}
      loading={loading}
      empty={empty}
      sort={sort}
      onSort={onSort}
      onRowActivate={onOpen}
      activeKey={activeKey}
    />
  );
}
