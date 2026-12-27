import { useCallback, useDeferredValue, useId, useMemo, useState } from 'react';
import {
  CalendarRangeIcon,
  FolderKanbanIcon,
  KanbanSquareIcon,
  ListIcon,
  ListTodoIcon,
  PencilIcon,
  PlusIcon,
  type LucideIcon,
} from 'lucide-react';
import { Btn, Chip, chromeText, cn, EmptyState } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { formatFieldValue, type ErpEntityField } from '@erp/kit/entity';
import { localIsoDay } from '@erp/kit/days';
import { formatCount } from '@erp/kit/format';
import { getEntity, listEntities } from '@erp-platform/api/client';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { useErpCan, useErpCurrency } from '@erp/hooks/useErpSession';
import { useQueryParam, useQueryText } from '@erp/hooks/useQueryParam';
import { useRefLabels } from '@erp/hooks/useRefLabels';
import { useScreenPref, useViewMode } from '@erp/hooks/useScreenPref';
import { ArchivedRibbon } from '@erp/components/ArchivedRibbon';
import { AttachmentsPanel } from '@erp/components/AttachmentsPanel';
import { CustomFieldsSection } from '@erp/components/CustomFields';
import { usePageKeys } from '@erp/components/pageKeys';
import { RecordActions, RecordPanels } from '@erp/components/RecordExtensions';
import { ButtonLink } from '@erp/components/ButtonLink';
import { LoadFailed as RefreshFailed } from '@erp/components/CommerceBlocks';
import { ErpLoading } from '@erp/components/ErpLoading';
import { ErpPage } from '@erp/components/ErpPage';
import { LoadFailed, SearchField } from '@erp/components/HubParts';
import { RecordLoadFailed } from '@erp/components/RecordLoadFailed';
import { NewButton } from '@erp/components/NewButton';
import {
  ErpEmpty,
  ErpStack,
  ErpSwitch,
  ErpToolbar,
  SplitView,
  ViewToggle,
} from '@erp/components/PageKit';
import { RecordAutomationBar } from '@erp/components/RecordAutomationBar';
import { RefreshButton } from '@erp/components/RefreshButton';
import { Segments } from '@erp/components/Segments';
import { CHIP_TONE } from '@erp/components/tones';
import { useUnsavedChanges } from '@erp/components/UnsavedChanges';
import { assigneeColumns, projectProgress, projectTimeline } from '../lib/projectDetail';
import { fieldIn, projectBoardPath, projectRecordPath, text } from '../lib/records';
import {
  parseGrouping,
  TASK_GROUPINGS,
  TASK_VIEWS,
  visibleTasks,
  type TaskView,
} from '../lib/taskBoard';
import { compareTasks, taskBoardFilter } from '../lib/workBoard';
import { projectsSurface } from '../lib/projects';
import { ProjectFigures } from '../components/ProjectFigures';
import { ProjectInspector, useTaskDraft } from '../components/ProjectInspector';
import { TaskBoard } from '../components/TaskBoard';
import { Avatar, TASK_CARD_FIELDS } from '../components/taskParts';
import {
  SaveAsTemplateButton,
  TaskFromTemplateButton,
} from '../components/templates/TemplateButtons';

const LIMIT = 200;

const VIEW_OPTIONS: readonly { value: TaskView; label: string; icon: LucideIcon }[] = [
  { value: 'board', label: 'Board', icon: KanbanSquareIcon },
  { value: 'list', label: 'List', icon: ListIcon },
];

const field = (key: string) => fieldIn(projectsSurface.fields, key);

const STATUS_FIELD = field('status');
const PRIORITY_FIELD = field('priority');
const START_FIELD = field('start_date');
const END_FIELD = field('end_date');
const OWNER_REFS: readonly ErpEntityField[] = [field('owner_id')];

/**
 * `/erp/collaboration/project?id=<id>`: one project (linear-erp ProjectsHub
 * detail) — status, owner, dates and budget; its tasks by stage or by
 * person, moved by drag or read as a list; how far along the work is against
 * the calendar; and, in a hideable side panel, a quick way to add a task.
 */
export default function ProjectDetailPage() {
  const [id] = useQueryParam('id', '');
  const [by, setBy] = useQueryParam<string>('by', 'status');
  const grouping = parseGrouping(by);
  const can = useErpCan();
  const currency = useErpCurrency();
  const [view, setView] = useViewMode(TASK_VIEWS, 'board');
  const [hideCompleted, setHideCompleted] = useScreenPref<boolean>('hideCompleted', false);
  const [panelOpen, setPanelOpen] = useScreenPref<boolean>('inspector', true);
  const [query, setQuery] = useQueryText('q');
  const filterQuery = useDeferredValue(query);
  const [discussionDirty, setDiscussionDirty] = useState(false);
  const { guard, prompt } = useUnsavedChanges(discussionDirty, {
    title: 'Discard your comment?',
    body: 'What you wrote in the project discussion has not been posted or saved.',
  });
  const [draft, setDraft] = useTaskDraft(id);
  const [focusAdd, setFocusAdd] = useState(false);
  const addFocused = useCallback(() => setFocusAdd(false), []);
  const tasksHeading = useId();

  const project = useErpResource(id ? `entity:Project:collab-detail:${id}` : null, (signal) =>
    getEntity('Project', id, signal),
  );
  const tasks = useErpResource(id ? `entity:Task:collab-project:${id}` : null, (signal) =>
    listEntities('Task', {
      size: LIMIT,
      sort: '-created_at',
      filter: taskBoardFilter(id),
      fields: TASK_CARD_FIELDS,
      signal,
    }),
  );
  const record = project.data;
  const owners = useRefLabels(OWNER_REFS, record ? [record] : []);
  const all = useMemo(() => [...(tasks.data?.items ?? [])].sort(compareTasks), [tasks.data]);
  const shown = useMemo(
    () => visibleTasks(all, { hideCompleted, query: filterQuery }),
    [all, hideCompleted, filterQuery],
  );
  const progress = useMemo(() => projectProgress(all), [all]);
  const people = useMemo(() => assigneeColumns(all), [all]);

  const refresh = () => {
    project.reload();
    tasks.reload();
  };
  usePageKeys({ r: { run: refresh, label: 'Refresh project' } }, Boolean(id));

  const clearFilters = () => {
    setQuery('');
    setHideCompleted(false);
  };

  const startTask = () => {
    setPanelOpen(true);
    setFocusAdd(true);
  };

  const changePanel = (open: boolean) => {
    if (open) setPanelOpen(true);
    else guard(() => setPanelOpen(false));
  };

  if (!id) {
    return (
      <ErpPage size="default" icon={FolderKanbanIcon} eyebrow="Projects" title="Project">
        <EmptyState
          icon={<FolderKanbanIcon />}
          title="No project picked"
          hint="Open a project from the projects list."
          action={
            <ButtonLink to={erpModulePath('collaboration', 'projects')} variant="primary">
              Go to projects
            </ButtonLink>
          }
        />
      </ErpPage>
    );
  }

  if (!record) {
    return (
      <ErpPage size="default" icon={FolderKanbanIcon} eyebrow="Projects" title="Project">
        {project.error ? (
          <RecordLoadFailed
            noun="project"
            title="This project could not load"
            record={project}
            onRetry={refresh}
            back={{ to: erpModulePath('collaboration', 'projects'), label: 'All projects' }}
          />
        ) : (
          <ErpLoading label="Loading the project" />
        )}
      </ErpPage>
    );
  }

  const name = text(record, 'name') || 'Untitled project';
  const client = text(record, 'client_name');
  const ownerId = text(record, 'owner_id');
  const owner = owners.get(ownerId) ?? 'Manager';
  const statusOption = STATUS_FIELD.options?.find((o) => o.value === text(record, 'status'));
  const loadingTasks = tasks.loading && !tasks.data;
  const tasksFailed = tasks.error !== null && !tasks.data;
  const ctx = { refLabels: owners, fallbackCurrency: currency };
  const boardPath = projectBoardPath(id);

  return (
    <ErpPage
      size="default"
      icon={FolderKanbanIcon}
      eyebrow="Projects"
      title={name}
      description={[client && `For ${client}`, text(record, 'description')]
        .filter(Boolean)
        .join(' · ')}
      actions={
        <>
          {can('tasks:create') && (
            <>
              <NewButton noun="task" onClick={startTask} />
              <TaskFromTemplateButton project={record} />
            </>
          )}
          <ButtonLink
            to={boardPath}
            variant="ghost"
            icon={<KanbanSquareIcon className="size-3.5" />}
          >
            Work board
          </ButtonLink>
          {can('projects:edit') && (
            <ButtonLink
              to={projectRecordPath(id)}
              variant="ghost"
              icon={<PencilIcon className="size-3.5" />}
            >
              Edit and status
            </ButtonLink>
          )}
          {can('projects:create') && <SaveAsTemplateButton kind="project" id={id} />}
          <RecordActions entity="Project" record={record} onChanged={refresh} />
          <RefreshButton
            loading={project.loading || tasks.loading}
            onClick={refresh}
            updatedAt={[project.updatedAt, tasks.updatedAt]}
          />
        </>
      }
    >
      <ErpStack>
        <ArchivedRibbon record={record} />
        <RecordAutomationBar entity="Project" recordId={id} recordLabel={name} record={record} />
        <div className="flex flex-wrap items-center gap-2">
          {statusOption && (
            <Chip tone={CHIP_TONE[statusOption.tone ?? 'neutral']}>{statusOption.label}</Chip>
          )}
          {text(record, 'priority') && (
            <Chip tone="muted" icon={null}>
              {`${formatFieldValue(PRIORITY_FIELD, record, ctx)} priority`}
            </Chip>
          )}
          {ownerId && (
            <span className={cn(chromeText.sm, 'inline-flex items-center gap-1.5 text-ink2')}>
              <Avatar name={owner} />
              {owner}
              <span className="text-ink3">manages it</span>
            </span>
          )}
          <span className={cn(chromeText.xs, 'ms-auto inline-flex items-center gap-1 text-ink3')}>
            <CalendarRangeIcon aria-hidden="true" className="size-3.5" />
            {[
              formatFieldValue(START_FIELD, record, ctx) || 'No start date',
              formatFieldValue(END_FIELD, record, ctx) || 'open-ended',
            ].join(' – ')}
          </span>
        </div>

        <ProjectFigures
          progress={progress}
          timeline={projectTimeline(record, localIsoDay())}
          loading={loadingTasks}
          busy={tasks.loading}
          failed={tasksFailed}
          boardPath={boardPath}
        />

        <SplitView
          inspectorTitle="Project panel"
          width="20rem"
          open={panelOpen}
          onOpenChange={changePanel}
          inspectorResetKeys={[id]}
          inspector={
            <ProjectInspector
              key={id}
              project={record}
              tasks={all}
              progress={progress}
              people={people}
              currency={currency}
              refLabels={owners}
              tasksLoading={loadingTasks}
              tasksFailed={tasksFailed}
              draft={draft}
              onDraftChange={setDraft}
              focusAdd={focusAdd}
              onAddFocused={addFocused}
              onDiscussionDirtyChange={setDiscussionDirty}
            />
          }
        >
          <CustomFieldsSection
            entity="Project"
            record={record}
            permission="projects:edit"
            className="mb-[var(--erp-gap,0.5rem)]"
          />
          <RecordPanels
            entity="Project"
            record={record}
            tabs
            className="mb-[var(--erp-gap,0.5rem)]"
          />
          <ErpStack as="section" tight aria-labelledby={tasksHeading} className="min-w-0">
            <ErpToolbar
              label="Task options"
              sticky
              start={
                <>
                  <h2 id={tasksHeading} className={cn(chromeText.sm, 'm-0 font-semibold text-ink')}>
                    Tasks
                  </h2>
                  <SearchField
                    label="Find a task"
                    placeholder="Find a task by title"
                    value={query}
                    onChange={setQuery}
                    className="w-48 max-w-full"
                    slashFocus
                  />
                  <Segments
                    label="Group the tasks"
                    options={TASK_GROUPINGS}
                    value={grouping}
                    onChange={(next) => setBy(next)}
                  />
                  {(tasks.data?.total ?? 0) > LIMIT && (
                    <span className={cn(chromeText.xs, 'text-warn')}>
                      {`The newest ${formatCount(LIMIT)} of ${formatCount(tasks.data?.total ?? 0)} tasks`}
                    </span>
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
                  <ViewToggle
                    label="Show tasks as"
                    options={VIEW_OPTIONS}
                    value={view}
                    onChange={setView}
                  />
                </>
              }
            />
            {tasks.error && tasks.data && (
              <RefreshFailed
                quiet
                what="the latest tasks"
                error={tasks.error}
                onRetry={tasks.reload}
              />
            )}
            {tasksFailed ? (
              <LoadFailed
                title="The tasks could not load"
                error={tasks.error}
                onRetry={tasks.reload}
              />
            ) : !loadingTasks && all.length === 0 ? (
              <ErpEmpty
                className="py-5"
                icon={<ListTodoIcon />}
                title="No tasks on this project yet"
                hint={
                  can('tasks:create')
                    ? 'Add the first one in the project panel; it starts in To do.'
                    : 'Tasks the team adds to this project appear here.'
                }
                {...(can('tasks:create')
                  ? {
                      action: (
                        <Btn
                          variant="primary"
                          icon={<PlusIcon className="size-3.5" />}
                          onClick={startTask}
                        >
                          Add a task
                        </Btn>
                      ),
                    }
                  : {})}
              />
            ) : (
              <TaskBoard
                label="Project tasks"
                view={view}
                grouping={grouping}
                tasks={shown}
                people={people}
                hideCompleted={hideCompleted}
                loading={loadingTasks}
                currency={currency}
                showLinked={false}
                query={filterQuery}
                onClearFilters={clearFilters}
              />
            )}
          </ErpStack>
        </SplitView>
        <AttachmentsPanel entity="Project" recordId={id} />
      </ErpStack>
      {prompt}
    </ErpPage>
  );
}
