import { useId, useMemo, useState } from 'react';
import { useNavigate } from 'react-router-dom';
import {
  TemplateFields,
  TemplateText,
  templateFieldId,
  useTemplateDraft,
} from '@linearbits/shared/templates/ui';
import { areBackendCodesEnabled } from '@linearbits/sdk';
import { Btn, chromeText, cn, Field, useToast } from '@linearbits/sdk/ui';
import type { ErpRecord } from '@erp/kit/entity';
import { dayMediumLabel } from '@erp/kit/days';
import { countOf } from '@erp/kit/format';
import { getEntity } from '@erp-platform/api/client';
import { invalidateErpResources, useErpResource } from '@erp-platform/api/useErpResource';
import { useErpBootstrap, useErpCan } from '@erp/hooks/useErpSession';
import { RefPicker } from '@erp/components/RefPicker';
import { useTemplateFacts } from '@erp/components/templates/useTemplateFacts';
import { taskRecordPath, text } from '../../lib/records';
import { PRIORITY_OPTIONS } from '../../lib/tasks';
import { answersToKeep, relaxVariables, withoutGaps } from '../../lib/templateFill';
import { taskRunStep } from '../../lib/templatePlan';
import { createTemplateRun } from '../../lib/templateRun';
import type { TaskTemplate } from '../../lib/templatePayloads';
import { StepPicker } from './StepPicker';
import { hoursLabel, InlineSegments } from './TemplateCards';
import { TemplateFormSheet, type ActiveRun } from './TemplateFormSheet';
import { useRunState, type TaskTemplates } from './useWorkTemplates';

/** Fill in a task template, look at the task, and create it with its steps. */
export function TaskTemplateForm({
  template,
  templates,
  project: given,
  onBack,
  onClose,
}: {
  readonly template: TaskTemplate;
  readonly templates: TaskTemplates;
  /** The project the task goes on, when the form opens from one. */
  readonly project?: ErpRecord | undefined;
  readonly onBack?: (() => void) | undefined;
  readonly onClose: () => void;
}) {
  const can = useErpCan();
  const modules = useErpBootstrap().data?.enabledModules;
  const navigate = useNavigate();
  const toast = useToast();
  const prefix = useId();
  const [asked, setAsked] = useState(false);
  const [projectId, setProjectId] = useState('');
  const [assignee, setAssignee] = useState('');
  const [added, setAdded] = useState<readonly string[]>([]);
  const [skipped, setSkipped] = useState<ReadonlySet<string>>(new Set());
  const [active, setActive] = useState<ActiveRun | null>(null);
  const state = useRunState(active?.run ?? null);

  const canPickProject =
    !given && can('projects:view') && areBackendCodesEnabled(['timesheets'], modules);
  const picked = useErpResource(
    projectId ? `entity:Project:template:${projectId}` : null,
    (signal) => getEntity('Project', projectId, signal),
  );
  const project = given ?? (projectId ? picked.data : undefined);
  const { facts, currency } = useTemplateFacts({
    client: project ? text(project, 'client_name') : '',
    project: project ? text(project, 'name') : '',
  });

  const { payload } = template;
  const asks = useMemo(
    () => ({
      ...template,
      variables: relaxVariables(template, [payload.title, payload.checklist, payload.due]),
    }),
    [payload, template],
  );
  const draft = useTemplateDraft(asks, {
    context: facts,
    remembered: templates.view.answers,
    currency,
  });
  const result = draft.render();

  const steps = [
    ...payload.checklist.map((source, index) => ({
      key: `t${index}`,
      source,
      text: result.checklist[index] ?? '',
    })),
    ...added.map((item, index) => ({ key: `a${index}`, source: item, text: item })),
  ].filter((item) => item.text.trim());
  const kept = steps.filter((item) => !skipped.has(item.key));
  const typed = Object.values(draft.resolved).some((item) => item.origin === 'typed');

  const goTo = (key: string) => {
    const field = document.getElementById(templateFieldId(prefix, key));
    field?.scrollIntoView({ block: 'center' });
    field?.focus();
  };

  const run = async (next: ActiveRun) => {
    const outcome = await next.run.start();
    if (outcome.done > 0) invalidateErpResources('entity:Task:');
    if (!outcome.finished) return;
    const id = outcome.steps[0]?.createdId;
    toast.push(
      'Task created',
      'success',
      id ? { label: 'Open it', onClick: () => void navigate(taskRecordPath(id)) } : undefined,
    );
    onClose();
  };

  const waiting = projectId !== '' && !picked.data;
  const create = () => {
    const first = draft.unfinished[0];
    if (first || waiting) {
      setAsked(true);
      if (first) goTo(first.key);
      return;
    }
    const root = taskRunStep(result, {
      checklist: kept.map((item) => item.text),
      project,
      assignee,
      templateId: templates.rowIds.has(template.id) ? template.id : undefined,
    });
    templates.view.library.markUsed(template.id, answersToKeep(draft.variables, draft.values));
    const next = { root, run: createTemplateRun([root]) };
    setActive(next);
    void run(next);
  };

  const priority = PRIORITY_OPTIONS.find((option) => option.value === result.priority)?.label;
  const due = dayMediumLabel(result.due);
  const factsLine = [
    due && `Due ${due}`,
    priority && `${priority} priority`,
    payload.hours !== null && `About ${hoursLabel(payload.hours)}`,
    project && `On ${text(project, 'name') || 'this project'}`,
  ].filter(Boolean);

  return (
    <TemplateFormSheet
      noun="task"
      title={template.title}
      subtitle={template.when ?? template.description}
      dirty={typed || added.length > 0}
      active={active}
      state={state}
      warning={
        asked && draft.unfinished.length > 0
          ? `Fill in ${countOf(draft.unfinished.length, 'more field')} to create the task.`
          : asked && waiting
            ? picked.error
              ? 'The project could not load. Pick it again, or leave it out.'
              : 'Loading the project.'
            : undefined
      }
      createLabel={
        kept.length > 0 ? `Create task with ${countOf(kept.length, 'step')}` : 'Create task'
      }
      onCreate={create}
      onRetry={() => active && void run(active)}
      onEdit={() => setActive(null)}
      onBack={onBack}
      onClose={onClose}
      finished={<Btn onClick={onClose}>Close</Btn>}
    >
      <TemplateFields
        variables={draft.variables}
        resolved={draft.resolved}
        onChange={draft.setValue}
        onReset={draft.resetValue}
        contextLabel={project ? 'From the project' : 'Filled in for you'}
        problems={asked ? draft.problems : undefined}
        currency={currency}
        idPrefix={prefix}
      />
      {(canPickProject || can('tasks:assign')) && (
        <div className="grid gap-3 sm:grid-cols-2">
          {can('tasks:assign') && (
            <Field label="Assign to" hint="They get a notification.">
              <RefPicker
                entity="AssignableMember"
                name="assigned_to"
                label="Assign to"
                value={assignee}
                onChange={setAssignee}
                placeholder="Search people"
                allowCreate={false}
              />
            </Field>
          )}
          {canPickProject && (
            <Field label="Project" hint="Leave it empty for a task on its own.">
              <RefPicker
                entity="Project"
                name="project_id"
                label="Project"
                value={projectId}
                onChange={setProjectId}
                placeholder="Search projects"
                allowCreate={false}
              />
            </Field>
          )}
        </div>
      )}
      <section aria-label="The task" className="flex min-w-0 flex-col gap-2">
        <h3 className={cn(chromeText.sm, 'm-0 font-semibold text-ink')}>The task</h3>
        <div className="flex flex-col gap-2 rounded-[var(--radius)] border border-edge bg-panel2 p-3">
          <TemplateText
            segments={draft.segments(payload.title)}
            onPickGap={goTo}
            className="font-semibold"
          />
          <p className={cn(chromeText.xs, 'm-0 text-ink3')}>{factsLine.join(' · ')}</p>
          {payload.description && (
            <TemplateText segments={draft.segments(payload.description)} onPickGap={goTo} />
          )}
        </div>
        {withoutGaps(result.description) !== result.description.trim() &&
          /\[\[/.test(result.description) && (
            <p className={cn(chromeText.xs, 'm-0 text-ink3')}>
              Lines with an empty blank are left out of the description.
            </p>
          )}
      </section>
      <StepPicker
        title="Steps"
        summary={
          steps.length > 0 ? `${kept.length} of ${steps.length} added as subtasks` : undefined
        }
        steps={steps.map((item) => ({
          key: item.key,
          label: <InlineSegments segments={draft.segments(item.source)} />,
          on: !skipped.has(item.key),
        }))}
        onToggle={(key) =>
          setSkipped((before) => {
            const next = new Set(before);
            if (!next.delete(key)) next.add(key);
            return next;
          })
        }
        onAdd={(item) => setAdded((before) => [...before, item])}
        addLabel="Add a step"
        addPlaceholder="Add a step of your own"
      />
    </TemplateFormSheet>
  );
}
