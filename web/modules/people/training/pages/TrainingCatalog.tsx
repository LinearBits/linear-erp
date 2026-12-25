import type { RefObject } from 'react';
import { BookOpenIcon, LayoutGridIcon, Rows3Icon } from 'lucide-react';
import {
  Btn,
  chromeText,
  cn,
  EmptyState,
  EmptyStatePresentational,
  Skeleton,
} from '@linearbits/sdk/ui';
import type { CollectedPages } from '@erp/kit/collectPages';
import { countOf, showingOf } from '@erp/kit/format';
import type { ErpResource } from '@erp-platform/api/useErpResource';
import { FirstVisitOrArchived } from '@erp/components/ArchivedOnlyEmpty';
import { LoadFailed, NoMatches, SearchField } from '@erp/components/HubParts';
import { NewButton } from '@erp/components/NewButton';
import {
  ErpGrid,
  ErpSection,
  ErpStack,
  ErpSwitch,
  ErpToolbar,
  ViewToggle,
  type ViewToggleOption,
} from '@erp/components/PageKit';
import { Segments } from '@erp/components/Segments';
import { coursesPath } from '../lib/links';
import { COURSE_SORTS, type CourseCard, type CourseSort } from '../lib/trainingHub';
import { CourseCards, CourseTable } from './CourseCatalog';

export type CourseView = 'active' | 'all';
export type CatalogLayout = 'cards' | 'table';

const LAYOUTS: readonly ViewToggleOption<CatalogLayout>[] = [
  { value: 'cards', label: 'Cards', icon: LayoutGridIcon },
  { value: 'table', label: 'Table', icon: Rows3Icon },
];
export const LAYOUT_MODES = LAYOUTS.map((layout) => layout.value);

/** The hub's course catalog: search, the active/all switch, and the cards or table layout. */
export function TrainingCatalog({
  courses,
  coursesFailed,
  cards,
  query,
  setQuery,
  deferredQuery,
  searchRef,
  view,
  setView,
  sort,
  setSort,
  layout,
  setLayout,
  showBreakdown,
  setShowBreakdown,
  activeCourses,
  courseCount,
  canEnrollments,
  canCreateCourse,
  enrollmentFigures,
  searchedOut,
  outsideView,
  nameOf,
  openCourse,
  activeKey,
}: {
  readonly courses: ErpResource<CollectedPages<unknown>>;
  readonly coursesFailed: boolean;
  readonly cards: readonly CourseCard[];
  readonly query: string;
  readonly setQuery: (next: string) => void;
  readonly deferredQuery: string;
  readonly searchRef: RefObject<HTMLInputElement | null>;
  readonly view: CourseView;
  readonly setView: (next: CourseView, how: { readonly push: boolean }) => void;
  readonly sort: CourseSort;
  readonly setSort: (next: CourseSort | null) => void;
  readonly layout: CatalogLayout;
  readonly setLayout: (mode: CatalogLayout) => void;
  readonly showBreakdown: boolean;
  readonly setShowBreakdown: (value: boolean) => void;
  readonly activeCourses: number;
  readonly courseCount: number;
  readonly canEnrollments: boolean;
  readonly canCreateCourse: boolean;
  readonly enrollmentFigures: boolean;
  readonly searchedOut: boolean;
  readonly outsideView: number;
  readonly nameOf: (id: string) => string;
  readonly openCourse: (card: CourseCard) => void;
  readonly activeKey: string | null;
}) {
  const firstVisit = courses.data !== undefined && courseCount === 0;
  const newCourse = canCreateCourse && <NewButton noun="course" to={`${coursesPath()}?new=1`} />;
  const emptyView = {
    icon: <BookOpenIcon />,
    title: view === 'active' ? 'No active courses' : 'No courses to show',
    hint: 'Add a course or activate one so employees can be enrolled.',
    action: (
      <div className="flex flex-wrap justify-center gap-2">
        {newCourse}
        {view === 'active' && (
          <Btn onClick={() => setView('all', { push: true })}>Show all courses</Btn>
        )}
      </div>
    ),
  };

  return (
    <ErpSection
      id="catalog"
      title="Catalog"
      icon={BookOpenIcon}
      count={courses.data ? cards.length : undefined}
      resetKeys={[deferredQuery, view, layout, sort]}
      landmark
      padded
    >
      {coursesFailed ? (
        <LoadFailed
          title="Courses could not load"
          error={courses.error}
          onRetry={courses.reload}
          bare
        />
      ) : (
        <ErpStack tight>
          <ErpToolbar
            label="Catalog view"
            sticky
            start={
              <>
                <SearchField
                  inputRef={searchRef}
                  value={query}
                  onChange={setQuery}
                  label="Search courses"
                  placeholder="Search name, code, or type"
                  slashFocus
                  className="w-full max-w-xs"
                />
                <Segments<CourseView>
                  label="Courses to show"
                  value={view}
                  onChange={(next) => setView(next, { push: true })}
                  options={[
                    { value: 'active', label: 'Active', count: activeCourses },
                    { value: 'all', label: 'All', count: courseCount },
                  ]}
                />
              </>
            }
            end={
              <>
                {canEnrollments && layout === 'cards' && (
                  <ErpSwitch
                    checked={showBreakdown}
                    onChange={setShowBreakdown}
                    label="Enrollment mix"
                  />
                )}
                <ViewToggle
                  label="Catalog layout"
                  options={LAYOUTS}
                  value={layout}
                  onChange={setLayout}
                />
              </>
            }
          />
          {courses.data?.truncated && (
            <p role="status" className={cn(chromeText.xs, 'm-0 text-warn')}>
              {`${showingOf(courses.data.items.length, courses.data.total, 'course')} by name; search covers only these.`}
            </p>
          )}
          {searchedOut && courses.data ? (
            <NoMatches
              query={deferredQuery}
              hint={
                outsideView > 0
                  ? `${countOf(outsideView, 'draft or retired course')} ${outsideView === 1 ? 'matches' : 'match'} this search.`
                  : 'Try another name, code, or type.'
              }
              action={
                outsideView > 0 ? (
                  <Btn
                    onClick={() => {
                      searchRef.current?.focus();
                      setView('all', { push: true });
                    }}
                  >
                    Show all courses
                  </Btn>
                ) : undefined
              }
              onClear={() => setQuery('')}
              clearLabel="Clear search"
              bare
            />
          ) : firstVisit ? (
            <FirstVisitOrArchived
              entity="TrainingCourse"
              scope="training-hub"
              plural="courses"
              icon={BookOpenIcon}
              listPath={coursesPath()}
              action={newCourse}
            >
              <EmptyStatePresentational
                icon={BookOpenIcon}
                title={canCreateCourse ? 'Add your first course' : 'No courses yet'}
                description="Employees can be enrolled in a course once it is active."
              >
                {newCourse}
              </EmptyStatePresentational>
            </FirstVisitOrArchived>
          ) : layout === 'table' ? (
            <CourseTable
              cards={cards}
              ownerOf={nameOf}
              showEnrollments={enrollmentFigures}
              showStatus={view === 'all'}
              loading={!courses.data}
              empty={emptyView}
              sort={sort}
              onSort={(next) => setSort(COURSE_SORTS.find((key) => key === next) ?? null)}
              onOpen={openCourse}
              activeKey={activeKey}
            />
          ) : !courses.data ? (
            <ErpGrid min="18rem" role="status" label="Loading courses">
              {[0, 1, 2, 3].map((n) => (
                <Skeleton key={n} className="h-32 w-full" />
              ))}
            </ErpGrid>
          ) : cards.length === 0 ? (
            <EmptyState
              icon={emptyView.icon}
              title={emptyView.title}
              hint={emptyView.hint}
              action={emptyView.action}
            />
          ) : (
            <CourseCards
              cards={cards}
              ownerOf={nameOf}
              showEnrollments={enrollmentFigures && showBreakdown}
            />
          )}
        </ErpStack>
      )}
    </ErpSection>
  );
}
