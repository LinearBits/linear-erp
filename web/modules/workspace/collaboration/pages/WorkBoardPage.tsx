import { useDeferredValue, useId, useMemo, useRef } from 'react';
import { Link } from 'react-router-dom';
import {
  AlarmClockIcon,
  ArrowRightIcon,
  CheckCircle2Icon,
  FlameIcon,
  KanbanSquareIcon,
  ListIcon,
  ListTodoIcon,
  RefreshCwIcon,
  type LucideIcon,
} from 'lucide-react';
import { areBackendCodesEnabled } from '@linearbits/sdk';
import {
  Btn,
  chromeText,
  cn,
  EmptyStatePresentational,
  focusRing,
  INPUT_CLS,
  Notice,
} from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { formatCount, formatPercent } from '@erp/kit/format';
import { listEntities } from '@erp-platform/api/client';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { useErpBootstrap, useErpCan, useErpCurrency } from '@erp/hooks/useErpSession';
import { useQueryParam, useQueryText } from '@erp/hooks/useQueryParam';
import { useScreenPref, useViewMode } from '@erp/hooks/useScreenPref';
import { FirstVisitOrArchived } from '@erp/components/ArchivedOnlyEmpty';
import { KpiStripSkeleton, LoadFailed as RefreshFailed } from '@erp/components/CommerceBlocks';
import { ErpPage } from '@erp/components/ErpPage';
import { KpiRow, LoadFailed, SearchField } from '@erp/components/HubParts';
import { NewButton } from '@erp/components/NewButton';
import { ErpEmpty, ErpStack, ErpSwitch, ErpToolbar, ViewToggle } from '@erp/components/PageKit';
import { RecordAutomationBar } from '@erp/components/RecordAutomationBar';
import { RefreshButton } from '@erp/components/RefreshButton';
import { Segments } from '@erp/components/Segments';
import { StatTile } from '@erp/components/charts/StatParts';
import { assigneeColumns } from '../lib/projectDetail';
import { projectPagePath, text } from '../lib/records';
import {
  DEADLINE_VIEWS,
  parseGrouping,
  PRIORITY_VIEWS,
  TASK_GROUPINGS,
  TASK_VIEWS,
  visibleTasks,
  type DeadlineView,
  type PriorityView,
  type TaskView,
} from '../lib/taskBoard';
import { boardStats, compareDeadlines, compareTasks, taskBoardFilter } from '../lib/workBoard';
import { TaskBoard } from '../components/TaskBoard';
import { TASK_CARD_FIELDS } from '../components/taskParts';
import { TaskFromTemplateButton } from '../components/templates/TemplateButtons';

const LIMIT = 200;
const ALL_PROJECTS = taskBoardFilter('');

const PRIORITIES: readonly PriorityView[] = PRIORITY_VIEWS.map((p) => p.value);

const VIEW_OPTIONS: readonly { value: TaskView; label: string; icon: LucideIcon }[] = [
  { value: 'board', label: 'Board', icon: KanbanSquareIcon },
  { value: 'list', label: 'List', icon: ListIcon },
];

interface Tile {
  readonly label: string;
  readonly value: string;
  readonly hint: string;
  readonly icon: LucideIcon;
  readonly tone?: 'warn' | 'bad' | 'good' | undefined;
}

/**
 * `/erp/collaboration/board`: the work board (linear-erp `TaskKanban`) — the
 * team's tasks by stage or by the person holding them, dragged (or moved from
 * each card's menu) between columns, for one project or all of them. Moving a
 * card between people reassigns it. The same tasks also read as a list.
 */
export default function WorkBoardPage() {
  const can = useErpCan();
  const currency = useErpCurrency();
  const modules = useErpBootstrap().data?.enabledModules;
  const canViewProjects = can('projects:view') && areBackendCodesEnabled(['timesheets'], modules);
  const [projectParam, setProject] = useQueryParam('project', '');
  const projectId = canViewProjects ? projectParam : '';
  const [by, setBy] = useQueryParam<string>('by', 'status');
  const grouping = parseGrouping(by);
  const [priority, setPriority] = useQueryParam<PriorityView>('priority', 'all', {
    allowed: PRIORITIES,
  });
  const [assignee, setAssignee] = useQueryParam('assignee', '');
  const [deadline, setDeadline] = useQueryParam<DeadlineView>('due', 'all', {
    allowed: DEADLINE_VIEWS,
  });
  const [order, setOrder] = useQueryParam<'priority' | 'due' | 'newest'>('sort', 'priority', {
    allowed: ['priority', 'due', 'newest'],
  });
  const [query, setQuery] = useQueryText('q');
  const filterQuery = useDeferredValue(query);
  const [view, setView] = useViewMode(TASK_VIEWS, 'board');
  const [hideCompleted, setHideCompleted] = useScreenPref<boolean>('hideCompleted', false);

  const projects = useErpResource(
    canViewProjects ? 'entity:Project:board-filter' : null,
    (signal) =>
      listEntities('Project', {
        size: 200,
        sort: 'name',
        fields: ['id', 'name', 'status', 'client_name'],
        signal,
      }),
  );
  const tasks = useErpResource(`entity:Task:board:${projectId}`, (signal) =>
    listEntities('Task', {
      size: LIMIT,
      sort: '-created_at',
      filter: taskBoardFilter(projectId),
      fields: TASK_CARD_FIELDS,
      signal,
    }),
  );

  const all = useMemo(() => {
    const rows = [...(tasks.data?.items ?? [])];
    if (order === 'newest') return rows;
    return rows.sort(order === 'due' ? compareDeadlines : compareTasks);
  }, [tasks.data, order]);
  const shown = useMemo(
    () => visibleTasks(all, { priority, query: filterQuery, hideCompleted, assignee, deadline }),
    [all, priority, filterQuery, hideCompleted, assignee, deadline],
  );
  const stats = useMemo(() => boardStats(all), [all]);
  const people = useMemo(() => assigneeColumns(all), [all]);
  const project = (projects.data?.items ?? []).find((p) => p.id === projectId);
  const loadingFirst = tasks.loading && !tasks.data;
  const failed = tasks.error !== null && !tasks.data;
  const empty = !loadingFirst && !failed && all.length === 0;
  const firstVisit = empty && !projectId;
  const canCreate = can('tasks:create');
  const tasksHeading = useId();
  const projectSelect = useRef<HTMLSelectElement>(null);
  const newTask = `${erpModulePath('collaboration', 'tasks')}?new=1`;

  const clearFilters = () => {
    setQuery('');
    setPriority('all');
    setAssignee('');
    setDeadline('all');
    setHideCompleted(false);
  };

  const showAllWork = () => {
    projectSelect.current?.focus();
    setProject(null);
  };

  const retryProjects = () => {
    projectSelect.current?.focus();
    projects.reload();
  };

  const tiles: readonly Tile[] = [
    {
      label: 'Open',
      value: formatCount(stats.open),
      hint: `${formatCount(stats.inProgress)} in progress · ${formatCount(stats.review)} in review`,
      icon: ListTodoIcon,
    },
    {
      label: 'Overdue',
      value: formatCount(stats.overdue),
      hint: 'Past their due date',
      icon: AlarmClockIcon,
      tone: stats.overdue > 0 ? 'bad' : undefined,
    },
    {
      label: 'High and urgent',
      value: formatCount(stats.urgent),
      hint: 'Open, by priority',
      icon: FlameIcon,
      tone: stats.urgent > 0 ? 'warn' : undefined,
    },
    {
      label: 'Completed',
      value: formatCount(stats.completed),
      hint:
        stats.open + stats.completed > 0
          ? `${formatPercent((stats.completed / (stats.open + stats.completed)) * 100, 0)} of the board`
          : 'Nothing yet',
      icon: CheckCircle2Icon,
      tone: 'good',
    },
  ];

  return (
    <ErpPage
      size="full"
      icon={KanbanSquareIcon}
      eyebrow="Collaboration"
      title="Work board"
      description="The team's tasks by stage or by person. Drag a card, or use its Move menu, to change its stage or who holds it."
      actions={
        <>
          {canCreate && !firstVisit && <NewButton noun="task" to={newTask} />}
          {canCreate && <TaskFromTemplateButton project={project} />}
          <RecordAutomationBar entity="Task" />
          <RefreshButton
            loading={tasks.loading}
            onClick={tasks.reload}
            updatedAt={tasks.updatedAt}
          />
        </>
      }
    >
      <ErpStack>
        {loadingFirst ? (
          <KpiStripSkeleton count={tiles.length} />
        ) : (
          <KpiRow label="Board figures" busy={tasks.loading}>
            {tiles.map((t) => (
              <StatTile
                key={t.label}
                label={t.label}
                value={failed ? '—' : t.value}
                hint={failed ? 'Tasks could not load' : t.hint}
                icon={t.icon}
                tone={failed ? undefined : t.tone}
              />
            ))}
          </KpiRow>
        )}

        <ErpStack as="section" aria-labelledby={tasksHeading} className="min-w-0">
          <h2 id={tasksHeading} className="sr-only">
            Tasks
          </h2>
          <ErpToolbar
            label="Board options"
            sticky
            start={
              <>
                {canViewProjects && (
                  <select
                    ref={projectSelect}
                    aria-label="Project"
                    className={cn(INPUT_CLS, 'erp-select w-56 max-w-full')}
                    value={projectId}
                    onChange={(e) => setProject(e.target.value)}
                  >
                    <option value="">All work</option>
                    {projectId && !project && <option value={projectId}>This project</option>}
                    {(projects.data?.items ?? []).map((p) => (
                      <option key={String(p.id)} value={String(p.id)}>
                        {text(p, 'name') || 'Untitled project'}
                      </option>
                    ))}
                  </select>
                )}
                {canViewProjects && projects.error && !projects.data && (
                  <Btn
                    variant="quiet"
                    icon={<RefreshCwIcon className="size-3.5" />}
                    onClick={retryProjects}
                  >
                    Projects could not load · Try again
                  </Btn>
                )}
                <SearchField
                  label="Find a task"
                  placeholder="Find a task by title"
                  value={query}
                  onChange={setQuery}
                  className="w-56 max-w-full"
                  slashFocus
                />
                <Segments
                  label="Priority"
                  options={PRIORITY_VIEWS}
                  value={priority}
                  onChange={setPriority}
                />
                <select
                  aria-label="Filter by assignee"
                  className={cn(INPUT_CLS, 'erp-select w-44 max-w-full')}
                  value={assignee}
                  onChange={(event) => setAssignee(event.target.value)}
                >
                  <option value="">Everyone</option>
                  {assignee && !people.some((person) => person.id === assignee) && (
                    <option value={assignee}>Selected assignee</option>
                  )}
                  {people.map((person) => (
                    <option key={person.id} value={person.id}>
                      {person.title}
                    </option>
                  ))}
                </select>
                <select
                  aria-label="Filter by deadline"
                  className={cn(INPUT_CLS, 'erp-select w-44 max-w-full')}
                  value={deadline}
                  onChange={(event) => setDeadline(event.target.value as DeadlineView)}
                >
                  <option value="all">All deadlines</option>
                  <option value="overdue">Overdue</option>
                  <option value="today">Due today</option>
                  <option value="week">Next 7 days</option>
                  <option value="undated">No due date</option>
                </select>
                <select
                  aria-label="Sort tasks"
                  className={cn(INPUT_CLS, 'erp-select w-44 max-w-full')}
                  value={order}
                  onChange={(event) => setOrder(event.target.value as typeof order)}
                >
                  <option value="priority">Priority first</option>
                  <option value="due">Earliest due first</option>
                  <option value="newest">Newest first</option>
                </select>
                {project && (
                  <Link
                    to={projectPagePath(projectId)}
                    className={cn(
                      chromeText.xs,
                      focusRing,
                      'inline-flex items-center gap-1 font-medium text-[var(--eh-ink)] hover:underline',
                    )}
                  >
                    Open project
                    <ArrowRightIcon aria-hidden="true" className="size-3 rtl:-scale-x-100" />
                  </Link>
                )}
              </>
            }
            end={
              <>
                <ErpSwitch
                  label="Hide completed"
                  checked={hideCompleted}
                  onChange={setHideCompleted}
                />
                <Segments
                  label="Group the board"
                  options={TASK_GROUPINGS}
                  value={grouping}
                  onChange={(next) => setBy(next)}
                />
                <ViewToggle
                  label="Show tasks as"
                  options={VIEW_OPTIONS}
                  value={view}
                  onChange={setView}
                />
              </>
            }
          />

          {tasks.error &&
            (tasks.data ? (
              <RefreshFailed
                quiet
                what="the latest tasks"
                error={tasks.error}
                onRetry={tasks.reload}
              />
            ) : (
              <LoadFailed
                title="The tasks could not load"
                error={tasks.error}
                onRetry={tasks.reload}
              />
            ))}

          {(tasks.data?.total ?? 0) > LIMIT && (
            <Notice
              badge="Sample"
              badgeTone="warning"
              title={`Showing the ${formatCount(LIMIT)} newest of ${formatCount(tasks.data?.total ?? 0)} tasks`}
              description={
                canViewProjects && !projectId
                  ? 'Pick a project to narrow the board, or use the tasks list.'
                  : 'Older tasks are on the tasks list.'
              }
            />
          )}

          {failed ? null : firstVisit ? (
            <FirstVisitOrArchived
              entity="Task"
              scope="board"
              filter={ALL_PROJECTS}
              plural="tasks"
              icon={ListTodoIcon}
              listPath={erpModulePath('collaboration', 'tasks')}
              action={canCreate && <NewButton noun="task" to={newTask} />}
            >
              <EmptyStatePresentational
                icon={ListTodoIcon}
                title={canCreate ? 'Add your first task' : 'No tasks yet'}
                description="Tasks the team adds appear here by stage."
              >
                {canCreate && <NewButton noun="task" to={newTask} />}
              </EmptyStatePresentational>
            </FirstVisitOrArchived>
          ) : empty ? (
            <ErpEmpty
              className="py-5"
              icon={<ListTodoIcon />}
              title={`No tasks on ${(project && text(project, 'name')) || 'this project'}`}
              hint="Pick another project, or show all work."
              action={
                <Btn variant="ghost" onClick={showAllWork}>
                  Show all work
                </Btn>
              }
            />
          ) : (
            <TaskBoard
              label="Tasks"
              view={view}
              grouping={grouping}
              tasks={shown}
              people={people}
              hideCompleted={hideCompleted}
              loading={loadingFirst}
              currency={currency}
              showLinked={!projectId}
              showSheetSubtitle
              query={filterQuery}
              onClearFilters={clearFilters}
            />
          )}
        </ErpStack>
      </ErpStack>
    </ErpPage>
  );
}
