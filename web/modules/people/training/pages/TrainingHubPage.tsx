import { useDeferredValue, useMemo, useRef, useState } from 'react';
import { useNavigate } from 'react-router-dom';
import { BookOpenIcon, GraduationCapIcon, SparklesIcon, UsersIcon } from 'lucide-react';
import { Btn, chromeText, cn } from '@linearbits/sdk/ui';
import { collectPages } from '@erp/kit/collectPages';
import { localIsoDay } from '@erp/kit/days';
import type { ErpEntityField } from '@erp/kit/entity';
import { countOf, formatCount } from '@erp/kit/format';
import { learnCourseIdFromTrainingCode } from '@erp/kit/learnTraining';
import { listEntities } from '@erp-platform/api/client';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { useErpCan } from '@erp/hooks/useErpSession';
import { useQueryParam, useQueryText } from '@erp/hooks/useQueryParam';
import { useRefLabels } from '@erp/hooks/useRefLabels';
import { useScreenPref, useViewMode } from '@erp/hooks/useScreenPref';
import { LoadFailed as InlineLoadFailed } from '@erp/components/CommerceBlocks';
import { ErpPage } from '@erp/components/ErpPage';
import { HubLink } from '@erp/components/HubParts';
import { useListCursor } from '@erp/components/pageKeys';
import { ErpGrid, ErpStack, SplitView } from '@erp/components/PageKit';
import { RefreshButton } from '@erp/components/RefreshButton';
import { courseLink, coursesPath, enrollmentsPath } from '../lib/links';
import {
  COURSE_FIELDS,
  COURSE_SORTS,
  courseCards,
  ENROLLMENT_FIELDS,
  learnEnrollments,
  matchesCourse,
  sortCourseCards,
  summarizeTraining,
  toCourse,
  toEnrollment,
  type Course,
  type CourseCard,
  type CourseSort,
  type Enrollment,
} from '../lib/trainingHub';
import {
  LAYOUT_MODES,
  TrainingCatalog,
  type CatalogLayout,
  type CourseView,
} from './TrainingCatalog';
import { TrainingKpis } from './TrainingKpis';
import { ImportLearnSheet } from './ImportLearnSheet';
import { AttentionList, LearnProgressSection, type AttentionItem } from './TrainingLists';

const MAX_PAGES = 5;
const LIST_SHOWN = 8;
const REFS: readonly ErpEntityField[] = [
  { key: 'employee_id', label: 'Employee', type: 'ref', refEntity: 'Employee' },
  { key: 'owner_employee_id', label: 'Owner', type: 'ref', refEntity: 'Employee' },
];

const COURSE_VIEWS: readonly CourseView[] = ['active', 'all'];
const VIEW_STATUSES: Readonly<Record<CourseView, readonly string[]>> = {
  active: ['active'],
  all: ['active', 'draft', 'retired'],
};

/**
 * `/erp/training` (linear-erp `TrainingHub`): the course catalog with each
 * course's enrollments, and the training that is late or about to lapse.
 */
export default function TrainingHubPage() {
  const can = useErpCan();
  const today = localIsoDay();
  const navigate = useNavigate();
  const [importOpen, setImportOpen] = useState(false);
  const [query, setQuery] = useQueryText('q');
  const searchRef = useRef<HTMLInputElement>(null);
  const deferredQuery = useDeferredValue(query);
  const [view, setView] = useQueryParam<CourseView>('courses', 'active', {
    allowed: COURSE_VIEWS,
  });
  const [sort, setSort] = useQueryParam<CourseSort>('sort', '-enrolled', { allowed: COURSE_SORTS });
  const [layout, setLayout] = useViewMode<CatalogLayout>(LAYOUT_MODES, 'cards', 'catalog-view');
  const [showBreakdown, setShowBreakdown] = useScreenPref<boolean>('card-breakdown', true);
  const canEnrollments = can('training_enrollments:view');
  const canCreateCourse = can('training_courses:create');

  const courses = useErpResource('entity:TrainingCourse:training-hub', (signal) =>
    collectPages(
      (page, size) =>
        listEntities('TrainingCourse', { page, size, sort: 'name', fields: COURSE_FIELDS, signal }),
      { maxPages: 2 },
    ),
  );
  const enrollments = useErpResource(
    canEnrollments ? 'entity:TrainingEnrollment:training-hub' : null,
    (signal) =>
      collectPages(
        (page, size) =>
          listEntities('TrainingEnrollment', {
            page,
            size,
            sort: '-enrolled_at',
            fields: ENROLLMENT_FIELDS,
            signal,
          }),
        { maxPages: MAX_PAGES },
      ),
  );

  const courseRows = useMemo(
    () => (courses.data?.items ?? []).map(toCourse).filter((c): c is Course => c !== null),
    [courses.data],
  );
  const enrollmentRows = useMemo(
    () =>
      (enrollments.data?.items ?? []).map(toEnrollment).filter((e): e is Enrollment => e !== null),
    [enrollments.data],
  );
  const courseById = useMemo(() => new Map(courseRows.map((c) => [c.id, c])), [courseRows]);
  const learnRows = useMemo(
    () => learnEnrollments(courseRows, enrollmentRows, learnCourseIdFromTrainingCode),
    [courseRows, enrollmentRows],
  );
  const summary = useMemo(() => summarizeTraining(enrollmentRows, today), [enrollmentRows, today]);
  const cards = useMemo(
    () =>
      sortCourseCards(
        courseCards(courseRows, enrollmentRows, today, VIEW_STATUSES[view]).filter((card) =>
          matchesCourse(card.course, deferredQuery),
        ),
        sort,
      ),
    [courseRows, enrollmentRows, today, view, deferredQuery, sort],
  );
  const openCourse = (card: CourseCard) => void navigate(courseLink(card.course.id));
  const cursor = useListCursor(cards, (card) => card.course.id, {
    onOpen: openCourse,
    enabled: layout === 'table',
  });
  const activeCourses = courseRows.filter((c) => c.status === 'active').length;
  const attention = useMemo<readonly AttentionItem[]>(
    () => [
      ...summary.overdue.map((e) => ({ e, kind: 'overdue' as const })),
      ...summary.expiring.map((e) => ({ e, kind: 'expiring' as const })),
      ...summary.expiredRows.map((e) => ({ e, kind: 'expired' as const })),
    ],
    [summary],
  );
  const existingCodes = useMemo(
    () => new Set(courseRows.map((c) => c.code.toUpperCase())),
    [courseRows],
  );

  const labelled = useMemo(() => {
    const ids = new Set([
      ...attention.map((a) => a.e.id),
      ...learnRows.slice(0, LIST_SHOWN).map((row) => row.enrollment.id),
    ]);
    return [
      ...(enrollments.data?.items ?? []).filter((r) => ids.has(String(r.id))),
      ...(courses.data?.items ?? []),
    ];
  }, [attention, learnRows, enrollments.data, courses.data]);
  const names = useRefLabels(REFS, labelled);
  const nameOf = (id: string) => (id ? (names.get(id) ?? 'Employee') : '');

  const reload = () => {
    courses.reload();
    enrollments.reload();
  };
  const refreshError =
    [courses, enrollments].find((read) => read.error && read.data !== undefined)?.error ?? null;

  const searchedOut = deferredQuery.trim() !== '' && cards.length === 0;
  const outsideView = useMemo(
    () =>
      searchedOut && view !== 'all'
        ? courseRows.filter(
            (c) =>
              VIEW_STATUSES.all.includes(c.status) &&
              !VIEW_STATUSES[view].includes(c.status) &&
              matchesCourse(c, deferredQuery),
          ).length
        : 0,
    [searchedOut, view, courseRows, deferredQuery],
  );

  const coursesFailed = Boolean(courses.error) && !courses.data;
  const enrollmentsFailed = Boolean(enrollments.error) && !enrollments.data;
  const enrollmentFigures = canEnrollments && enrollments.data !== undefined;

  const catalog = (
    <TrainingCatalog
      courses={courses}
      coursesFailed={coursesFailed}
      cards={cards}
      query={query}
      setQuery={setQuery}
      deferredQuery={deferredQuery}
      searchRef={searchRef}
      view={view}
      setView={setView}
      sort={sort}
      setSort={setSort}
      layout={layout}
      setLayout={setLayout}
      showBreakdown={showBreakdown}
      setShowBreakdown={setShowBreakdown}
      activeCourses={activeCourses}
      courseCount={courseRows.length}
      canEnrollments={canEnrollments}
      canCreateCourse={canCreateCourse}
      enrollmentFigures={enrollmentFigures}
      searchedOut={searchedOut}
      outsideView={outsideView}
      nameOf={nameOf}
      openCourse={openCourse}
      activeKey={cursor.activeKey}
    />
  );

  return (
    <ErpPage
      size="default"
      icon={GraduationCapIcon}
      eyebrow="Training"
      title="Training hub"
      description="The course catalog with each course’s enrollments, and the training that is late or about to lapse."
      actions={
        <>
          {canCreateCourse && (
            <Btn icon={<SparklesIcon className="size-3.5" />} onClick={() => setImportOpen(true)}>
              Import from Linear Learn
            </Btn>
          )}
          <RefreshButton
            loading={courses.loading || enrollments.loading}
            onClick={reload}
            updatedAt={
              canEnrollments ? [courses.updatedAt, enrollments.updatedAt] : courses.updatedAt
            }
          />
        </>
      }
    >
      <ErpStack>
        <TrainingKpis
          busy={Boolean(
            (courses.loading && courses.data) || (enrollments.loading && enrollments.data),
          )}
          courses={
            coursesFailed
              ? undefined
              : courses.data
                ? { active: activeCourses, total: courseRows.length }
                : null
          }
          summary={
            canEnrollments && !enrollmentsFailed ? (enrollments.data ? summary : null) : undefined
          }
        />
        {refreshError && (
          <InlineLoadFailed quiet what="the latest figures" error={refreshError} onRetry={reload} />
        )}
        {canEnrollments && enrollmentsFailed && (
          <InlineLoadFailed
            what="enrollments"
            error={enrollments.error}
            onRetry={enrollments.reload}
          />
        )}
        {enrollments.data?.truncated && (
          <p role="status" className={cn(chromeText.xs, 'm-0 text-warn')}>
            {`Figures cover the newest ${formatCount(enrollments.data.items.length)} of ${countOf(enrollments.data.total, 'enrollment')}.`}
          </p>
        )}

        <ErpGrid as="nav" min="16rem" fit label="Training screens">
          <HubLink
            to={coursesPath()}
            icon={BookOpenIcon}
            title="Courses"
            hint="Onboarding, compliance, skills, and more"
            meta={courses.data ? formatCount(courseRows.length) : undefined}
          />
          {canEnrollments && (
            <HubLink
              to={enrollmentsPath()}
              icon={UsersIcon}
              title="Enrollments"
              hint="Who is assigned what, and by when"
              meta={enrollments.data ? formatCount(enrollmentRows.length) : undefined}
            />
          )}
        </ErpGrid>

        {canEnrollments ? (
          <SplitView
            inspectorTitle="Training follow-up"
            prefKey="attention"
            width="24rem"
            inspector={
              <AttentionList
                items={attention}
                loading={!enrollments.data}
                error={enrollments.data ? null : enrollments.error}
                onRetry={enrollments.reload}
                nameOf={nameOf}
                courseById={courseById}
              />
            }
          >
            {catalog}
          </SplitView>
        ) : (
          catalog
        )}

        {canEnrollments && learnRows.length > 0 && (
          <LearnProgressSection rows={learnRows} limit={LIST_SHOWN} nameOf={nameOf} />
        )}
      </ErpStack>

      {canCreateCourse && (
        <ImportLearnSheet
          open={importOpen}
          onClose={() => setImportOpen(false)}
          existingCodes={existingCodes}
          onImported={courses.reload}
        />
      )}
    </ErpPage>
  );
}
