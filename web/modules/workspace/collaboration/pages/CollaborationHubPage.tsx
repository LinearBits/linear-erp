import { Link } from 'react-router-dom';
import {
  AlarmClockIcon,
  BellIcon,
  CheckSquareIcon,
  FolderKanbanIcon,
  KanbanSquareIcon,
  LayoutTemplateIcon,
  ListTodoIcon,
  UsersIcon,
} from 'lucide-react';
import { chromeText, cn, EmptyState, focusRing, INPUT_CLS, Meter } from '@linearbits/sdk/ui';
import { dayShortLabel, localDayOf, localIsoDay } from '@erp/kit/days';
import { erpModulePath } from '@erp/erpPaths';
import { formatCount, formatPercent } from '@erp/kit/format';
import { listEntities } from '@erp-platform/api/client';
import { useReviewResource } from '@erp/components/useReviewResource';
import { useQueryParam } from '@erp/hooks/useQueryParam';
import { useErpPrefsSlice } from '@erp/hooks/useErpPrefs';
import { useErpBootstrap, useErpCan, useErpCurrency } from '@erp/hooks/useErpSession';
import { ButtonLink } from '@erp/components/ButtonLink';
import { ErpPage } from '@erp/components/ErpPage';
import { CustomWidgetsSection } from '@erp/components/customWidgets/CustomWidgetsSection';
import { FieldValue } from '@erp/components/FieldValue';
import { KpiStripSkeleton, LoadFailed as RefreshFailed } from '@erp/components/CommerceBlocks';
import { HubLink, KpiRow, LoadFailed } from '@erp/components/HubParts';
import { ErpColumns, ErpGrid, ErpSection, ErpStack } from '@erp/components/PageKit';
import { RefreshButton } from '@erp/components/RefreshButton';
import { StatTile } from '@erp/components/charts/StatParts';
import { fieldIn, progressOf, projectPagePath, taskRecordPath, text } from '../lib/records';
import { dueInfo } from '../lib/workBoard';
import { projectsSurface } from '../lib/projects';
import { PRIORITY_OPTIONS, tasksSurface } from '../lib/tasks';
import { ListSkeleton } from '../components/ListSkeleton';
import { Avatar } from '../components/taskParts';

const OPEN_TASKS = { status: { $in: ['todo', 'in_progress', 'review'] } };

const TASK_STATUS = fieldIn(tasksSurface.fields, 'status');
const PROJECT_STATUS = fieldIn(projectsSurface.fields, 'status');
const TASK_LIMIT = 8;
const PROJECT_LIMIT = 6;

function PageControls({
  label,
  page,
  size,
  total,
  onPage,
}: {
  readonly label: string;
  readonly page: number;
  readonly size: number;
  readonly total: number | undefined;
  readonly onPage: (page: string | null) => void;
}) {
  if (page === 1 && (total ?? 0) <= size) return null;
  return (
    <div className={cn(chromeText.xs, 'flex items-center justify-end gap-3 p-2 text-ink2')}>
      <button
        tabIndex={page === 1 ? -1 : 0}
        type="button"
        className="disabled:opacity-50"
        disabled={page === 1}
        onClick={() => onPage(page > 2 ? String(page - 1) : null)}
      >
        Previous {label}
      </button>
      <span>Page {formatCount(page)}</span>
      <button
        tabIndex={page * size >= (total ?? 0) ? -1 : 0}
        type="button"
        className="disabled:opacity-50"
        disabled={page * size >= (total ?? 0)}
        onClick={() => onPage(String(page + 1))}
      >
        Next {label}
      </button>
    </div>
  );
}

/** `/erp/collaboration`: the team's open work, live projects, and unread notifications. */
export default function CollaborationHubPage() {
  const can = useErpCan();
  const currency = useErpCurrency();
  const enabled = useErpBootstrap().data?.enabledModules;
  const projectsOn =
    can('projects:view') && (!enabled || enabled.size === 0 || enabled.has('timesheets'));
  // Without tasks:view the task reads are refused: the hub shows the rest.
  const tasksOn = can('tasks:view');
  const notificationsOn = can('notifications:view');
  const [rawPriority, setPriority] = useQueryParam('priority', '');
  const priority = PRIORITY_OPTIONS.find((option) => option.value === rawPriority)?.value;
  const [rawTasksPage, setTasksPage] = useQueryParam('taskPage', '');
  const [rawProjectsPage, setProjectsPage] = useQueryParam('projectPage', '');
  const taskPage = /^[1-9]\d{0,5}$/.test(rawTasksPage) ? Number(rawTasksPage) : 1;
  const projectPage = /^[1-9]\d{0,5}$/.test(rawProjectsPage) ? Number(rawProjectsPage) : 1;
  const taskKey =
    taskPage === 1 && !priority
      ? 'entity:Task:collab-hub:open'
      : `entity:Task:collab-hub:open:${priority ?? 'all'}:${taskPage}`;
  const projectKey =
    projectPage === 1
      ? 'entity:Project:collab-hub:live'
      : `entity:Project:collab-hub:live:${projectPage}`;
  const tasks = useReviewResource(tasksOn ? taskKey : null, (signal) =>
    listEntities('Task', {
      size: TASK_LIMIT,
      page: taskPage,
      sort: 'due_at',
      filter: priority ? { ...OPEN_TASKS, priority } : OPEN_TASKS,
      fields: [
        'id',
        'title',
        'status',
        'priority',
        'due_at',
        'assigned_to_name',
        'linked_entity_name',
      ],
      signal,
    }),
  );
  const done = useReviewResource(tasksOn ? 'entity:Task:collab-hub:done' : null, (signal) =>
    listEntities('Task', { size: 1, filter: { status: 'completed' }, fields: ['id'], signal }),
  );
  const projects = useReviewResource(projectsOn ? projectKey : null, (signal) =>
    listEntities('Project', {
      size: PROJECT_LIMIT,
      page: projectPage,
      sort: '-start_date',
      filter: { status: { $in: ['planning', 'active', 'on_hold'] } },
      fields: ['id', 'name', 'status', 'progress', 'client_name', 'end_date'],
      signal,
    }),
  );
  const unread = useReviewResource(
    notificationsOn ? 'entity:Notification:collab-hub:unread' : null,
    (signal) =>
      listEntities('Notification', { size: 1, filter: { is_read: false }, fields: ['id'], signal }),
  );
  const openTasks = tasks.data?.items ?? [];
  const liveProjects = projects.data?.items ?? [];
  const overdue = openTasks.filter((t) => dueInfo(t)?.tone === 'bad').length;
  const ctx = { refLabels: new Map<string, string>(), fallbackCurrency: currency };
  const figures = [
    ...(tasksOn ? [tasks, done] : []),
    ...(projectsOn ? [projects] : []),
    ...(notificationsOn ? [unread] : []),
  ];
  const showKpis = useErpPrefsSlice((p) => p.showKpis);
  const figuresLoading = figures.some((r) => r.loading);
  const figuresFirstLoad = figuresLoading && figures.every((r) => !r.data);
  const stale = figures.filter(
    (r) =>
      (r.lastError || r.error) && (r === done || r === unread ? showKpis : r.data !== undefined),
  );
  const refresh = () => {
    for (const r of figures) r.reload();
  };
  const retryStale = () => {
    for (const r of stale) r.reload();
  };

  const dueNext = (
    <ErpSection
      title="Due next"
      icon={ListTodoIcon}
      description="Open tasks, soonest due first."
      actions={
        <select
          aria-label="Task priority"
          className={cn(INPUT_CLS, 'w-auto')}
          value={priority ?? ''}
          onChange={(event) => {
            setPriority(event.target.value || null);
            setTasksPage(null);
          }}
        >
          <option value="">All priorities</option>
          {PRIORITY_OPTIONS.map((option) => (
            <option key={option.value} value={option.value}>
              {option.label}
            </option>
          ))}
        </select>
      }
      landmark
      count={tasks.data ? openTasks.length : undefined}
    >
      {tasks.error && !tasks.data ? (
        <LoadFailed
          title="Open tasks could not load"
          error={tasks.error}
          onRetry={tasks.reload}
          bare
        />
      ) : !tasks.data ? (
        <ListSkeleton label="Loading tasks" className="p-[var(--erp-panel-pad,0.75rem)]" />
      ) : openTasks.length === 0 && (priority || taskPage > 1) ? (
        <EmptyState
          className="py-8"
          icon={<ListTodoIcon />}
          title="No tasks on this page"
          action={
            <button
              tabIndex={0}
              type="button"
              onClick={() => {
                setPriority(null);
                setTasksPage(null);
              }}
            >
              Show all open tasks
            </button>
          }
        />
      ) : openTasks.length === 0 ? (
        <EmptyState
          className="py-8"
          icon={<ListTodoIcon />}
          title="No open tasks"
          hint="Tasks the team adds appear here, soonest due first."
          {...(can('tasks:create')
            ? {
                action: (
                  <ButtonLink
                    to={`${erpModulePath('collaboration', 'tasks')}?new=1`}
                    variant="primary"
                  >
                    New task
                  </ButtonLink>
                ),
              }
            : {})}
        />
      ) : (
        <ul className="flex flex-col p-1.5">
          {openTasks.map((t) => {
            const due = dueInfo(t);
            const assignee = text(t, 'assigned_to_name');
            return (
              <li key={String(t.id)}>
                <Link
                  to={taskRecordPath(String(t.id))}
                  className={cn(
                    focusRing,
                    'flex min-w-0 items-center gap-2 rounded-[calc(var(--radius)-2px)] px-1.5 py-1.5 hover:bg-[var(--eh-soft)]',
                  )}
                >
                  <span className="min-w-0 flex-1">
                    <span className={cn(chromeText.sm, 'block truncate font-medium text-ink')}>
                      {text(t, 'title') || 'Untitled task'}
                    </span>
                    <span className={cn(chromeText.xs, 'block truncate text-ink3')}>
                      {[due?.label, text(t, 'linked_entity_name')].filter(Boolean).join(' · ') ||
                        'No due date'}
                    </span>
                  </span>
                  <FieldValue field={TASK_STATUS} record={t} context={ctx} />
                  {assignee && <Avatar name={assignee} />}
                </Link>
              </li>
            );
          })}
        </ul>
      )}
      <PageControls
        label="tasks"
        page={taskPage}
        size={TASK_LIMIT}
        total={tasks.data?.total}
        onPage={setTasksPage}
      />
    </ErpSection>
  );

  const projectsSection = (
    <ErpSection
      title="Live projects"
      icon={FolderKanbanIcon}
      description="Planning, active or on hold, newest first."
      landmark
      count={projects.data ? liveProjects.length : undefined}
    >
      {projects.error && !projects.data ? (
        <LoadFailed
          title="Projects could not load"
          error={projects.error}
          onRetry={projects.reload}
          bare
        />
      ) : !projects.data ? (
        <ListSkeleton label="Loading projects" className="p-[var(--erp-panel-pad,0.75rem)]" />
      ) : liveProjects.length === 0 && projectPage > 1 ? (
        <EmptyState className="py-8" icon={<FolderKanbanIcon />} title="No projects on this page" />
      ) : liveProjects.length === 0 ? (
        <EmptyState
          className="py-8"
          icon={<FolderKanbanIcon />}
          title="No live projects"
          hint="Projects in planning, active or on hold appear here."
          {...(can('projects:create')
            ? {
                action: (
                  <ButtonLink
                    to={`${erpModulePath('collaboration', 'projects')}?new=1`}
                    variant="primary"
                  >
                    New project
                  </ButtonLink>
                ),
              }
            : {})}
        />
      ) : (
        <ul className="flex flex-col p-1.5">
          {liveProjects.map((p) => {
            const progress = progressOf(p);
            const deadline = localDayOf(p['end_date']);
            const late = deadline && deadline < localIsoDay();
            return (
              <li key={String(p.id)}>
                <Link
                  to={projectPagePath(String(p.id))}
                  className={cn(
                    focusRing,
                    'flex min-w-0 flex-col gap-1 rounded-[calc(var(--radius)-2px)] px-1.5 py-1.5 hover:bg-[var(--eh-soft)]',
                  )}
                >
                  <span className="flex min-w-0 items-center gap-2">
                    <span
                      className={cn(chromeText.sm, 'min-w-0 flex-1 truncate font-medium text-ink')}
                    >
                      {text(p, 'name') || 'Untitled project'}
                    </span>
                    <FieldValue field={PROJECT_STATUS} record={p} context={ctx} />
                    <span className={cn(chromeText.xs, 'erp-num w-10 shrink-0 text-ink3')}>
                      {formatPercent(progress, 0)}
                    </span>
                  </span>
                  {deadline && (
                    <span className={cn(chromeText.xs, late ? 'text-danger' : 'text-ink3')}>
                      {late ? 'Past end date' : 'Ends'} {dayShortLabel(deadline)}
                    </span>
                  )}
                  <Meter
                    value={progress}
                    max={100}
                    tone="accent"
                    height={3}
                    label={`${formatPercent(progress, 0)} done`}
                  />
                </Link>
              </li>
            );
          })}
        </ul>
      )}
      <PageControls
        label="projects"
        page={projectPage}
        size={PROJECT_LIMIT}
        total={projects.data?.total}
        onPage={setProjectsPage}
      />
    </ErpSection>
  );

  return (
    <ErpPage
      size="default"
      icon={UsersIcon}
      eyebrow="Collaboration"
      title="Team hub"
      description="Open work by due date, live projects, and what was sent to you."
      actions={
        <>
          {tasksOn && (
            <ButtonLink
              to={erpModulePath('collaboration', 'board')}
              variant="primary"
              icon={<KanbanSquareIcon className="size-3.5" />}
            >
              Open work board
            </ButtonLink>
          )}
          {notificationsOn && (
            <ButtonLink
              to={erpModulePath('collaboration', 'notifications')}
              variant="ghost"
              icon={<BellIcon className="size-3.5" />}
            >
              Notifications
            </ButtonLink>
          )}
          <RefreshButton
            loading={figuresLoading}
            onClick={refresh}
            updatedAt={figures.map((r) => r.updatedAt)}
          />
        </>
      }
    >
      <ErpStack>
        {figures.length === 0 ? null : figuresFirstLoad ? (
          <KpiStripSkeleton count={figures.length + (tasksOn ? 1 : 0)} />
        ) : (
          <KpiRow label="Collaboration figures" busy={figuresLoading}>
            {tasksOn && (
              <>
                <StatTile
                  label={priority ? 'Filtered open tasks' : 'Open tasks'}
                  icon={ListTodoIcon}
                  value={tasks.data ? formatCount(tasks.data.total) : '—'}
                  hint="To do, in progress or in review"
                  to={erpModulePath('collaboration', 'board')}
                />
                <StatTile
                  label="Overdue on this page"
                  icon={AlarmClockIcon}
                  value={tasks.data ? formatCount(overdue) : '—'}
                  hint={`Of ${formatCount(openTasks.length)} shown`}
                  tone={overdue > 0 ? 'bad' : 'neutral'}
                />
                <StatTile
                  label="Completed"
                  icon={CheckSquareIcon}
                  value={done.data ? formatCount(done.data.total) : '—'}
                  hint="Tasks done"
                  tone="good"
                  to={`${erpModulePath('collaboration', 'tasks')}?status=completed`}
                />
              </>
            )}
            {projectsOn && (
              <StatTile
                label="Live projects"
                icon={FolderKanbanIcon}
                value={projects.data ? formatCount(projects.data.total) : '—'}
                hint="Planning, active or on hold"
                to={erpModulePath('collaboration', 'projects')}
              />
            )}
            {notificationsOn && (
              <StatTile
                label="Unread"
                icon={BellIcon}
                value={unread.data ? formatCount(unread.data.total) : '—'}
                hint="Notifications for you"
                tone={(unread.data?.total ?? 0) > 0 ? 'warn' : 'neutral'}
                to={erpModulePath('collaboration', 'notifications')}
              />
            )}
          </KpiRow>
        )}
        {stale.length > 0 && (
          <RefreshFailed
            quiet
            what="the latest figures"
            error={stale.length === 1 ? stale[0]?.lastError || stale[0]?.error : undefined}
            onRetry={retryStale}
          />
        )}

        {(tasksOn || projectsOn) && (
          <ErpGrid as="nav" min="14rem" fit label="Collaboration screens">
            {tasksOn && (
              <HubLink
                icon={KanbanSquareIcon}
                title="Work board"
                hint="Tasks by stage or by person, for one project or all."
                to={erpModulePath('collaboration', 'board')}
              />
            )}
            {projectsOn && (
              <HubLink
                icon={FolderKanbanIcon}
                title="Projects"
                hint="Each with its tasks, progress and calendar."
                to={erpModulePath('collaboration', 'projects')}
              />
            )}
            {tasksOn && (
              <HubLink
                icon={CheckSquareIcon}
                title="All tasks"
                hint="The full list, with search and filters."
                to={erpModulePath('collaboration', 'tasks')}
              />
            )}
            {tasksOn && can('tasks:create') && (
              <HubLink
                icon={LayoutTemplateIcon}
                title="Templates"
                hint="Start a task or a whole project with its steps and dates."
                to={erpModulePath('collaboration', 'templates')}
              />
            )}
          </ErpGrid>
        )}

        {tasksOn && projectsOn ? (
          <ErpColumns>
            {dueNext}
            {projectsSection}
          </ErpColumns>
        ) : tasksOn ? (
          dueNext
        ) : (
          projectsOn && projectsSection
        )}

        <CustomWidgetsSection dashboardKey="collaboration" currency={currency} />
      </ErpStack>
    </ErpPage>
  );
}
