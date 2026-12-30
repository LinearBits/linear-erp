import type { ErpRecord } from '@erp/kit/entity';
import { matchTerms } from '@erp/kit/termSearch';
import { DEFAULT_BODY, STARTER_TEMPLATES, type StarterTemplate } from './templates';

/** A `ServerlessFunction` row as the studio reads it. */
export interface EdgeFunction {
  readonly id: string;
  readonly name: string;
  readonly description: string;
  readonly active: boolean;
  readonly scriptBody: string;
  readonly updatedAt?: string | undefined;
}

export function versionOf(record: Readonly<Record<string, unknown>>): string | undefined {
  const at = record['updated_at'];
  return typeof at === 'string' ? at : undefined;
}

export function toEdgeFunction(record: ErpRecord): EdgeFunction {
  const body = record['script_body'];
  return {
    id: String(record.id ?? ''),
    name: String(record['name'] ?? ''),
    description: String(record['description'] ?? ''),
    active: record['active'] === true,
    scriptBody: typeof body === 'string' ? body : '',
    updatedAt: versionOf(record),
  };
}

/** The editor's working copy; an empty `id` is a function not created yet. */
export interface FunctionDraft {
  readonly id: string;
  readonly name: string;
  readonly description: string;
  readonly active: boolean;
  readonly body: string;
  /** The saved version being edited; a save names it, so it never replaces a newer one. */
  readonly updatedAt?: string | undefined;
}

export const EMPTY_DRAFT: FunctionDraft = {
  id: '',
  name: '',
  description: '',
  active: true,
  body: DEFAULT_BODY,
};

export function draftFrom(fn: EdgeFunction): FunctionDraft {
  return {
    id: fn.id,
    name: fn.name,
    description: fn.description,
    active: fn.active,
    body: fn.scriptBody.trim() ? fn.scriptBody : DEFAULT_BODY,
    updatedAt: fn.updatedAt,
  };
}

/** True when nothing differs, so switching away loses no edits. */
export function sameDraft(a: FunctionDraft, b: FunctionDraft): boolean {
  return (
    a.id === b.id &&
    a.name === b.name &&
    a.description === b.description &&
    a.active === b.active &&
    a.body === b.body
  );
}

export function cloneDraft(draft: FunctionDraft): FunctionDraft {
  return {
    ...draft,
    id: '',
    name: draft.name ? `${draft.name}-copy` : 'new-function',
    updatedAt: undefined,
  };
}

/** Fills the draft from a starter; a saved function keeps its name. */
export function withTemplate(draft: FunctionDraft, template: StarterTemplate): FunctionDraft {
  return {
    ...draft,
    name: draft.id ? draft.name : template.name,
    description: template.description,
    body: template.body,
  };
}

/** True when leaving the draft would lose typing; a starter applied as-is is not lost work. */
export function hasOwnEdits(draft: FunctionDraft, baseline: FunctionDraft): boolean {
  return (
    !sameDraft(draft, baseline) &&
    !STARTER_TEMPLATES.some((template) => sameDraft(draft, withTemplate(baseline, template)))
  );
}

export type StatusFilter = 'all' | 'active' | 'off';

export const STATUS_FILTERS: readonly StatusFilter[] = ['all', 'active', 'off'];

export function countByStatus(
  functions: readonly EdgeFunction[],
): Readonly<Record<StatusFilter, number>> {
  const active = functions.filter((fn) => fn.active).length;
  return { all: functions.length, active, off: functions.length - active };
}

export function filterFunctions(
  functions: readonly EdgeFunction[],
  query: string,
  status: StatusFilter,
): readonly EdgeFunction[] {
  const matches = matchTerms(query);
  return functions.filter(
    (fn) =>
      (status === 'all' || fn.active === (status === 'active')) && matches(fn.name, fn.description),
  );
}

export interface InvocationRun {
  readonly id: string;
  /** When the run started, in epoch milliseconds. */
  readonly at: number;
  readonly name: string;
  readonly durationMs: number;
  readonly ok: boolean;
  readonly preview: string;
  readonly payload?: string;
}

export const RUN_HISTORY_LIMIT = 10;

/** Puts the newest run first and keeps the last `RUN_HISTORY_LIMIT`. */
export function withRun(
  history: readonly InvocationRun[],
  run: InvocationRun,
): readonly InvocationRun[] {
  return [run, ...history.slice(0, RUN_HISTORY_LIMIT - 1)];
}

/** The invocation payload typed into the runner; blank sends `{}`. Throws on invalid JSON. */
export function parsePayload(text: string): unknown {
  return text.trim() ? (JSON.parse(text) as unknown) : {};
}

/** An invocation result as text: indented when `pretty`, on one line otherwise. */
export function resultText(value: unknown, pretty: boolean): string {
  return JSON.stringify(value ?? null, null, pretty ? 2 : undefined);
}
