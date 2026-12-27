import { inferTemplateVariable, templateKey } from '@linearbits/shared/templates';
import type { TemplateVariable } from '@linearbits/shared/templates';
import type { ErpRecord } from '@erp/kit/entity';
import { recordId, text } from './records';
import { TASK_TEMPLATE_CATEGORIES, type TaskTemplateCategory } from './templateSpec';
import { TASK_TEMPLATES } from './taskTemplates';
import {
  asHours,
  asPriority,
  dayTag,
  DUE_VARIABLE,
  priorityVariable,
  tidyText,
  type TaskTemplate,
} from './templatePayloads';

/** Rows of `erp.task_templates` read as templates the form can fill in. */

/** A test row older seeds shipped to every company. */
const RETIRED_ROWS = new Set(['ffd12fdc-5646-5bb4-8cbd-081b78f74b95']);

const CATEGORY_OF: Readonly<Record<string, TaskTemplateCategory>> = {
  bug: 'product',
  feature: 'product',
  review: 'product',
};

/** `[Topic]`, but not `[ ]`, `[x]`, `[[Topic]]` or a `[link](address)`. */
const BRACKETED = /(?<!\[)\[([^[\]\n]{1,60})\](?![\](])/g;
const NOT_A_BLANK = /^(?:x|tbd|tba|n\/a|\W*|to be .*)$/i;
const CHECK_LINE = /^\s*[-*]\s*\[[ xX]\]\s+(.+?)\s*$/;
const HEADING = /^\s*#{1,6}\s/;
const LEADING_PICTURES = /^[\p{Extended_Pictographic}\u{FE0F}\u{200D}\s]+/u;

/** Templates written with `[Topic]` for a blank, in the form the engine fills. */
export function fillableText(source: string, into: Map<string, TemplateVariable>): string {
  return source.replace(BRACKETED, (whole, inner: string) => {
    const label = inner.trim() === '#' ? 'Number' : inner.trim();
    if (NOT_A_BLANK.test(label)) return whole;
    const key = templateKey(label.toLowerCase());
    if (!key) return whole;
    if (!into.has(key)) into.set(key, inferTemplateVariable(key, label));
    return `{{${key}}}`;
  });
}

function checklistOf(value: unknown): string[] {
  if (!Array.isArray(value)) return [];
  return value.flatMap((item: unknown) => {
    const label =
      typeof item === 'string'
        ? item
        : typeof item === 'object' && item !== null
          ? ['title', 'text', 'label', 'name']
              .map((key) => (item as Record<string, unknown>)[key])
              .find((part) => typeof part === 'string')
          : undefined;
    return typeof label === 'string' && label.trim() ? [label.trim()] : [];
  });
}

/** The `- [ ] step` lines of a description, and the description without them. */
function splitCheckLines(description: string): { rest: string; steps: string[] } {
  const steps: string[] = [];
  const kept = description.split('\n').filter((line) => {
    const step = CHECK_LINE.exec(line)?.[1];
    if (step) steps.push(step);
    return !step;
  });
  if (steps.length === 0) return { rest: description, steps };
  const rest = kept.filter((line, index) => {
    if (!HEADING.test(line)) return true;
    const next = kept.slice(index + 1).find((other) => other.trim());
    return next !== undefined && !HEADING.test(next);
  });
  return { rest: rest.join('\n'), steps };
}

export function taskTemplateFromRow(row: ErpRecord): TaskTemplate | null {
  const id = recordId(row);
  const name = text(row, 'name').replace(LEADING_PICTURES, '');
  if (!id || !name) return null;
  const found = new Map<string, TemplateVariable>();
  const stored = checklistOf(row['default_checklist']);
  const split = splitCheckLines(text(row, 'description_template'));
  const category = text(row, 'category').toLowerCase();
  const known = TASK_TEMPLATE_CATEGORIES.find((item) => item.id === category)?.id;
  const payload = {
    title: fillableText(text(row, 'title_template') || name, found),
    description: tidyText(
      fillableText(stored.length > 0 ? text(row, 'description_template') : split.rest, found),
    ),
    checklist: (stored.length > 0 ? stored : split.steps).map((item) => fillableText(item, found)),
    priority: '{{priority}}',
    due: dayTag(DUE_VARIABLE.key),
    time: '',
    hours: asHours(row['estimated_hours']),
  };
  return {
    id,
    title: name,
    category: known ?? CATEGORY_OF[category] ?? 'general',
    ...(text(row, 'description') ? { description: text(row, 'description') } : {}),
    payload,
    variables: [
      ...found.values(),
      DUE_VARIABLE,
      priorityVariable(asPriority(row['default_priority'])),
    ],
  };
}

const READY_IDS = new Set(TASK_TEMPLATES.map((template) => template.id));

/** The company's shared templates, then the ready ones, each listed once. */
export function sharedTaskTemplates(rows: readonly ErpRecord[]): readonly TaskTemplate[] {
  const own = rows.flatMap((row) => {
    const id = recordId(row);
    if (READY_IDS.has(id) || RETIRED_ROWS.has(id) || row['is_active'] === false) return [];
    return taskTemplateFromRow(row) ?? [];
  });
  return own.length > 0 ? [...own, ...TASK_TEMPLATES] : TASK_TEMPLATES;
}

/** Which of the listed templates are the company's own rows. */
export function companyTemplateIds(templates: readonly TaskTemplate[]): ReadonlySet<string> {
  return new Set(templates.map((item) => item.id).filter((id) => !READY_IDS.has(id)));
}
