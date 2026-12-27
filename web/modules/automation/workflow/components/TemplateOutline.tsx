import { useMemo } from 'react';
import { chromeText, cn, RADIUS_CTRL } from '@linearbits/sdk/ui';
import { templateEffects, templateNeeds, templateOutline } from '../lib/templateOutline';
import type { SettingValues } from '../lib/templateSettings';
import type { WorkflowTemplate } from '../lib/templates';
import { KIND_VISUALS, stepIcon } from './visuals';

const MAX_INDENT = 4;

const HEADING = cn(chromeText.sm, 'm-0 font-semibold text-ink');

/** The steps of a template in the order they run, each under the answer that leads to it. */
export function TemplateSteps({
  template,
  values,
}: {
  readonly template: WorkflowTemplate;
  readonly values: SettingValues;
}) {
  const lines = useMemo(() => templateOutline(template, values), [template, values]);
  if (lines.length === 0) return null;
  return (
    <section className="flex flex-col gap-2">
      <h3 className={HEADING}>What it does</h3>
      <ol className="m-0 flex list-none flex-col gap-2 p-0">
        {lines.map(({ step, depth, lead, title, detail }) => {
          const Icon = stepIcon(step.kind, step.data);
          return (
            <li
              key={step.id}
              className="flex items-start gap-2"
              style={{ paddingInlineStart: `${Math.min(depth, MAX_INDENT)}rem` }}
            >
              <span
                aria-hidden="true"
                className={cn(
                  RADIUS_CTRL,
                  'grid size-6 shrink-0 place-items-center',
                  KIND_VISUALS[step.kind].tile,
                )}
              >
                <Icon className="size-3.5" />
              </span>
              <span className="min-w-0 flex-1 wrap-anywhere">
                <span className={cn(chromeText.sm, 'block text-ink')}>
                  {lead && <span className="font-medium text-ink3">{`${lead}: `}</span>}
                  {title}
                </span>
                {detail && <span className={cn(chromeText.xs, 'block text-ink3')}>{detail}</span>}
              </span>
            </li>
          );
        })}
      </ol>
    </section>
  );
}

function FactList({ title, items }: { readonly title: string; readonly items: readonly string[] }) {
  if (items.length === 0) return null;
  return (
    <section className="flex flex-col gap-1.5">
      <h3 className={HEADING}>{title}</h3>
      <ul className={cn(chromeText.sm, 'm-0 flex list-disc flex-col gap-1 ps-5 text-ink2')}>
        {items.map((item) => (
          <li key={item}>{item}</li>
        ))}
      </ul>
    </section>
  );
}

/** What has to be in place first, and what a run can leave behind. */
export function TemplateFacts({
  template,
  values,
}: {
  readonly template: WorkflowTemplate;
  readonly values: SettingValues;
}) {
  const needs = useMemo(() => templateNeeds(template, values), [template, values]);
  const effects = useMemo(() => templateEffects(template), [template]);
  return (
    <>
      <FactList title="What it needs" items={needs} />
      <FactList title="What one run can do" items={effects} />
    </>
  );
}
