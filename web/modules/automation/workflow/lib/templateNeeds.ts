import { entityNoun } from '@erp/kit/entity';
import { matchTerms } from '@erp/kit/termSearch';
import { shownFields } from './actionFields';
import { getAction, isUnset } from './actions';
import type { AutomationCatalog } from './automationCatalog';
import { recordTypeOfStart } from './eventPayloads';
import { answeredRecordType } from './stepOutputs';
import type { TemplateFilter, WorkflowTemplate } from './templates';

/** What a template works with: apps, kinds of record, and what somebody has to fill in. */
export interface TemplateNeeds {
  /** The app it is listed under, as a module code; empty when it is about none. */
  readonly app: string;
  /** Every app its records and events belong to. */
  readonly apps: readonly string[];
  readonly records: readonly string[];
  /** Settings its steps need and the template leaves empty: "Which role". */
  readonly toFillIn: readonly string[];
}

export type KnownApps = Pick<AutomationCatalog, 'entities' | 'triggers' | 'modules' | 'actions'>;

const once = (values: readonly string[]): readonly string[] => [
  ...new Set(values.filter((value) => value !== '')),
];

export function templateNeeds(
  template: WorkflowTemplate,
  catalog: KnownApps | undefined,
): TemplateNeeds {
  const types = new Map(catalog?.entities.map((entity) => [entity.type.toLowerCase(), entity]));
  const events = new Map(catalog?.triggers.map((trigger) => [trigger.eventName, trigger.module]));
  const records: string[] = [];
  const eventApps: string[] = [];
  const toFillIn: string[] = [];
  for (const { kind, data } of template.steps) {
    if (kind === 'trigger') {
      records.push(recordTypeOfStart(data));
      eventApps.push(events.get(data.event ?? '') ?? '');
    }
    const action = kind === 'action' ? getAction(data.actionType) : undefined;
    if (!action) continue;
    const params = data.params ?? {};
    const type =
      answeredRecordType(data) || (action.fixedInputs?.['entityType'] ?? params['entityType']);
    if (typeof type === 'string' && !type.includes('{{')) records.push(type.trim());
    for (const field of shownFields(action, params, catalog?.actions))
      if (field.required && isUnset(params[field.name])) toFillIn.push(field.label);
  }
  const known = once(records.map((type) => types.get(type.toLowerCase())?.type ?? type));
  const apps = once([
    ...known.map((type) => types.get(type.toLowerCase())?.module ?? ''),
    ...eventApps,
  ]);
  const tagged = template.tags.find((tag) => catalog && tag in catalog.modules);
  return { app: tagged ?? apps[0] ?? '', apps, records: known, toFillIn: once(toFillIn) };
}

/** The apps a template needs that are off; none while nobody knows which are on. */
export const appsOff = (
  { app, apps }: TemplateNeeds,
  modules: AutomationCatalog['modules'] | undefined,
): readonly string[] => once([app, ...apps]).filter((id) => modules?.[id] === false);

export interface ListedTemplate {
  readonly template: WorkflowTemplate;
  readonly needs: TemplateNeeds;
}

function fromSource({ source }: WorkflowTemplate, filter: TemplateFilter): boolean {
  switch (filter) {
    case 'builtin':
      return source === 'builtin';
    case 'library':
      return source === 'platform';
    case 'own':
      return source === 'workspace' || source === 'company';
    default:
      return true;
  }
}

/** The templates from a source whose name, words, app or records match the search. */
export function filterTemplates(
  listed: readonly ListedTemplate[],
  query: string,
  filter: TemplateFilter,
  appTitle: (app: string) => string,
): ListedTemplate[] {
  const matches = matchTerms(query);
  return listed.filter(
    ({ template, needs }) =>
      fromSource(template, filter) &&
      matches(
        template.name,
        template.description,
        template.trigger,
        ...template.steps.map((step) => step.title),
        ...(template.settings ?? []).map((setting) => setting.label),
        ...needs.toFillIn,
        ...template.tags,
        ...needs.apps.map(appTitle),
        ...needs.records.map(entityNoun),
      ),
  );
}

export interface TemplateGroup {
  readonly app: string;
  readonly title: string;
  readonly templates: readonly ListedTemplate[];
}

/** The templates by app, the apps by name; those about no app last. */
export function groupTemplates(
  listed: readonly ListedTemplate[],
  appTitle: (app: string) => string,
): readonly TemplateGroup[] {
  const byApp = new Map<string, ListedTemplate[]>();
  for (const item of listed) {
    const { app } = item.needs;
    byApp.set(app, [...(byApp.get(app) ?? []), item]);
  }
  return [...byApp]
    .map(([app, templates]) => ({
      app,
      title: app ? appTitle(app) : 'For any app',
      templates,
    }))
    .sort((a, b) => Number(!a.app) - Number(!b.app) || a.title.localeCompare(b.title));
}
