import { useId, useMemo, useState } from 'react';
import { useNavigate } from 'react-router-dom';
import {
  TemplateFields,
  TemplateText,
  templateFieldId,
  useTemplateDraft,
} from '@linearbits/shared/templates/ui';
import { Btn, chromeText, cn, Field, TextInput } from '@linearbits/sdk/ui';
import { addDays, dayRangeLabel, dayShortLabel, isIsoDay, localIsoDay } from '@erp/kit/days';
import { countOf } from '@erp/kit/format';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import { useTemplateFacts } from '@erp/components/templates/useTemplateFacts';
import { projectPagePath } from '../../lib/records';
import { answersToKeep, askedFor, relaxVariables } from '../../lib/templateFill';
import {
  finishDayOf,
  planDay,
  planLength,
  projectRunStep,
  startForFinish,
} from '../../lib/templatePlan';
import { createTemplateRun } from '../../lib/templateRun';
import { FINISH_KEY, START_KEY, type ProjectTemplate } from '../../lib/templatePayloads';
import { StepPicker } from './StepPicker';
import { InlineSegments } from './TemplateCards';
import { TemplateFormSheet, type ActiveRun } from './TemplateFormSheet';
import { useRunState, type ProjectTemplates } from './useWorkTemplates';

/** Pick the dates, fill in the blanks, look over the plan, and create the project with its tasks. */
export function ProjectTemplateForm({
  template,
  templates,
  onBack,
  onClose,
}: {
  readonly template: ProjectTemplate;
  readonly templates: ProjectTemplates;
  readonly onBack?: (() => void) | undefined;
  readonly onClose: () => void;
}) {
  const navigate = useNavigate();
  const prefix = useId();
  const [asked, setAsked] = useState(false);
  const [firstStart] = useState(() => localIsoDay());
  const [start, setStart] = useState(firstStart);
  const [skipped, setSkipped] = useState<ReadonlySet<number>>(new Set());
  const [active, setActive] = useState<ActiveRun | null>(null);
  const state = useRunState(active?.run ?? null);
  const { payload } = template;

  const end = isIsoDay(start) ? addDays(start, planLength(payload, skipped)) : '';
  const finish = finishDayOf(payload, start) || end;
  const { facts, currency } = useTemplateFacts({ [START_KEY]: start, [FINISH_KEY]: finish });
  const asks = useMemo(
    () => ({
      ...template,
      variables: relaxVariables(template, [
        payload.name,
        payload.client,
        payload.tasks.map((task) => [task.title, task.checklist]),
      ]),
    }),
    [payload, template],
  );
  const draft = useTemplateDraft(asks, {
    context: facts,
    remembered: templates.view.answers,
    currency,
  });
  const fields = askedFor(draft.variables);
  const unfinished = askedFor(draft.unfinished);
  const result = draft.render();
  const today = localIsoDay();

  const tasks = payload.tasks.map((task, index) => ({
    key: String(index),
    task,
    due: planDay(start, task.day),
    on: !skipped.has(index),
  }));
  const kept = tasks.filter((item) => item.on);
  const stepCount = kept.reduce((sum, item) => sum + item.task.checklist.length, 0);
  const late = kept.filter((item) => item.due !== null && item.due < today).length;
  const typed = Object.values(draft.resolved).some((item) => item.origin === 'typed');

  const goTo = (key: string) => {
    const field = document.getElementById(templateFieldId(prefix, key));
    field?.scrollIntoView({ block: 'center' });
    field?.focus();
  };

  const run = async (next: ActiveRun) => {
    const outcome = await next.run.start();
    if (outcome.done === 0) return;
    invalidateErpResources('entity:Project:');
    invalidateErpResources('entity:Task:');
  };

  const create = () => {
    const first = unfinished[0];
    if (!isIsoDay(start) || first) {
      setAsked(true);
      goTo(isIsoDay(start) && first ? first.key : START_KEY);
      return;
    }
    const root = projectRunStep(result, { start, skipped });
    templates.view.library.markUsed(template.id, answersToKeep(draft.variables, draft.values));
    const next = { root, run: createTemplateRun([root]) };
    setActive(next);
    void run(next);
  };

  const projectId = state?.steps[0]?.createdId;
  return (
    <TemplateFormSheet
      noun="project"
      title={template.title}
      subtitle={template.when ?? template.description}
      dirty={typed || start !== firstStart || skipped.size > 0}
      active={active}
      state={state}
      warning={
        asked && unfinished.length > 0
          ? `Fill in ${countOf(unfinished.length, 'more field')} to create the project.`
          : undefined
      }
      createLabel={`Create project with ${countOf(kept.length, 'task')}`}
      onCreate={create}
      onRetry={() => active && void run(active)}
      onEdit={() => setActive(null)}
      onBack={onBack}
      onClose={onClose}
      finished={
        <>
          <Btn variant="quiet" onClick={onClose}>
            Close
          </Btn>
          {projectId && (
            <Btn
              variant="primary"
              onClick={() => {
                onClose();
                void navigate(projectPagePath(projectId));
              }}
            >
              Open the project
            </Btn>
          )}
        </>
      }
    >
      <div className="grid gap-3 sm:grid-cols-2">
        <Field
          label="Start date"
          required
          {...(asked && !isIsoDay(start) ? { error: 'Pick a start date' } : {})}
        >
          <TextInput
            id={templateFieldId(prefix, START_KEY)}
            type="date"
            value={start}
            onChange={(event) => setStart(event.target.value)}
          />
        </Field>
        {payload.finish && (
          <Field
            label={payload.finish.label}
            hint={`${countOf(payload.finish.day, 'day')} after the start. Change either date and the other moves.`}
          >
            <TextInput
              type="date"
              value={finishDayOf(payload, start)}
              onChange={(event) => {
                if (event.target.value) setStart(startForFinish(payload, event.target.value));
              }}
            />
          </Field>
        )}
      </div>
      {late > 0 && (
        <p role="status" className={cn(chromeText.sm, 'm-0 text-warn')}>
          {`${countOf(late, 'task')} would be due before today. Move the dates, or untick what is done.`}
        </p>
      )}
      {fields.length > 0 && (
        <TemplateFields
          variables={fields}
          resolved={draft.resolved}
          onChange={draft.setValue}
          onReset={draft.resetValue}
          problems={asked ? draft.problems : undefined}
          currency={currency}
          idPrefix={prefix}
        />
      )}
      <section aria-label="The project" className="flex min-w-0 flex-col gap-2">
        <h3 className={cn(chromeText.sm, 'm-0 font-semibold text-ink')}>The project</h3>
        <div className="flex flex-col gap-2 rounded-[var(--radius)] border border-edge bg-panel2 p-3">
          <TemplateText
            segments={draft.segments(payload.name)}
            onPickGap={goTo}
            className="font-semibold"
          />
          {payload.description && (
            <TemplateText segments={draft.segments(payload.description)} onPickGap={goTo} />
          )}
        </div>
      </section>
      <StepPicker
        title="Tasks"
        summary={[
          stepCount > 0 && `${countOf(stepCount, 'step')} as subtasks`,
          end && dayRangeLabel(start, end, { year: 'auto' }),
        ]
          .filter(Boolean)
          .join(' · ')}
        steps={tasks.map((item) => ({
          key: item.key,
          on: item.on,
          label: (
            <span className="flex min-w-0 flex-wrap items-baseline justify-between gap-x-3">
              <span className="min-w-0">
                <InlineSegments segments={draft.segments(item.task.title)} />
              </span>
              <span className={cn(chromeText.xs, 'shrink-0 text-ink3 tabular-nums')}>
                {item.due ? dayShortLabel(item.due) : 'No due date'}
              </span>
            </span>
          ),
          detail:
            item.task.checklist.length > 0 ? (
              <details className={cn(chromeText.xs, 'ms-6 text-ink3')}>
                <summary className="w-fit cursor-pointer hover:text-ink">
                  {countOf(item.task.checklist.length, 'step')}
                </summary>
                <ul className="m-0 flex list-disc flex-col gap-0.5 py-1 ps-4">
                  {item.task.checklist.map((step, index) => (
                    <li key={index}>
                      <InlineSegments segments={draft.segments(step)} />
                    </li>
                  ))}
                </ul>
              </details>
            ) : null,
        }))}
        onToggle={(key) =>
          setSkipped((before) => {
            const next = new Set(before);
            const index = Number(key);
            if (!next.delete(index)) next.add(index);
            return next;
          })
        }
      />
    </TemplateFormSheet>
  );
}
