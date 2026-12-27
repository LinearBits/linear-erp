import { chromeText, cn } from '@linearbits/sdk/ui';
import { countOf } from '@erp/kit/format';
import { TemplateText } from '@linearbits/shared/templates/ui';
import { renderTemplateSegments } from '@linearbits/shared/templates';
import type { TemplateSegment, TemplateVariable } from '@linearbits/shared/templates';
import { planLength } from '../../lib/templatePlan';
import type { ProjectTemplate, TaskTemplate } from '../../lib/templatePayloads';

const SHOWN = 3;

/** Text with its blanks on one line, each blank shown by its name. */
export function InlineSegments({ segments }: { readonly segments: readonly TemplateSegment[] }) {
  return (
    <>
      {segments.map((segment, index) =>
        segment.kind === 'missing' ? (
          <span key={index} className="text-ink2 underline decoration-dotted underline-offset-2">
            {segment.text.replace(/^\[\[|\]\]$/g, '')}
          </span>
        ) : (
          segment.text
        ),
      )}
    </>
  );
}

function CardLines({
  lines,
  variables,
  more,
}: {
  readonly lines: readonly { readonly mark: string; readonly text: string }[];
  readonly variables: readonly TemplateVariable[] | undefined;
  readonly more: number;
}) {
  return (
    <ul className={cn(chromeText.xs, 'm-0 flex list-none flex-col gap-0.5 p-0 text-ink3')}>
      {lines.map((line, index) => (
        <li key={index} className="flex min-w-0 gap-1.5">
          <span aria-hidden="true" className="shrink-0 tabular-nums">
            {line.mark}
          </span>
          <span className="min-w-0 truncate">
            <InlineSegments segments={renderTemplateSegments(line.text, {}, { variables })} />
          </span>
        </li>
      ))}
      {more > 0 && <li>{`and ${more} more`}</li>}
    </ul>
  );
}

export function TaskTemplatePreview({ template }: { readonly template: TaskTemplate }) {
  const { checklist, description } = template.payload;
  if (checklist.length === 0) {
    return (
      <div className="line-clamp-3">
        <TemplateText
          segments={renderTemplateSegments(
            description || template.payload.title,
            {},
            {
              variables: template.variables,
            },
          )}
        />
      </div>
    );
  }
  return (
    <CardLines
      lines={checklist.slice(0, SHOWN).map((text) => ({ mark: '☐', text }))}
      variables={template.variables}
      more={checklist.length - SHOWN}
    />
  );
}

export const hoursLabel = (hours: number): string =>
  hours < 1 ? `${Math.round(hours * 60)} min` : countOf(hours, 'hour');

export function taskTemplateMeta(template: TaskTemplate, company: boolean): string {
  const { checklist, hours } = template.payload;
  return [
    company && 'Shared by your company',
    checklist.length > 0 && countOf(checklist.length, 'step'),
    hours !== null && hoursLabel(hours),
  ]
    .filter(Boolean)
    .join(' · ');
}

export function ProjectTemplatePreview({ template }: { readonly template: ProjectTemplate }) {
  const { tasks } = template.payload;
  return (
    <CardLines
      lines={tasks.slice(0, SHOWN).map((task) => ({
        mark: task.day === null ? '•' : `Day ${task.day + 1}`,
        text: task.title,
      }))}
      variables={template.variables}
      more={tasks.length - SHOWN}
    />
  );
}

export function projectTemplateMeta(template: ProjectTemplate): string {
  return [
    countOf(template.payload.tasks.length, 'task'),
    countOf(planLength(template.payload) + 1, 'day'),
  ].join(' · ');
}
