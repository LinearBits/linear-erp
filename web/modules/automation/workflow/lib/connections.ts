import {
  approvedRecord,
  isOwnRule,
  type ApprovalChainEntry,
  type RuleIndexEntry,
  type RulePlaces,
} from '@erp/components/automationIndex';
import { matchTerms } from '@erp/kit/termSearch';
import type { AutomationCatalog } from './automationCatalog';
import { recordTypeOfEvent } from './eventPayloads';
import { taggedEntities } from './recordTags';
import { momentOfEvent, momentOfPlace, startKindOf, startWords } from './startEvents';
import { recordTitle } from './valueChoices';
import type { WorkflowRow } from './workflowList';

/** What happens by itself in the business: every app, its records, and what acts on them when. */

/** A moment in the life of a record, or an action of an app, and what acts there. */
export interface Happening {
  readonly id: string;
  /** "When a sales order is created" */
  readonly when: string;
  readonly rules: readonly RuleIndexEntry[];
  readonly workflows: readonly WorkflowRow[];
  /** The place a new rule would take; empty where one stands already, or none can. */
  readonly ruleAt: string;
  /** The event a new workflow would start on; empty where nothing announces it. */
  readonly startsOn: string;
}

export interface ConnectedRecord {
  readonly id: string;
  /** Empty for what an app does that is about no kind of record. */
  readonly type: string;
  readonly title: string;
  /** Its app keeps it to itself: workflows can start on it, at more moments than are listed. */
  readonly kept: boolean;
  readonly moments: readonly Happening[];
  /** What a rule can stand before besides the moments: the actions of the app. */
  readonly actions: readonly Happening[];
  /** Rules that decide about it wherever the app asks them. */
  readonly rules: readonly RuleIndexEntry[];
  /** Workflows about it that start by hand, on a schedule, or from something else. */
  readonly workflows: readonly WorkflowRow[];
  readonly chains: readonly ApprovalChainEntry[];
  /** How many of them the company made itself. */
  readonly own: number;
}

export interface ConnectedApp {
  readonly title: string;
  readonly modules: readonly string[];
  /** The records something acts on first, then the others; what is about no record stands last of each. */
  readonly records: readonly ConnectedRecord[];
  /** How many of the list something acts on. */
  readonly used: number;
}

export interface Connections {
  /** The apps something acts in first. */
  readonly apps: readonly ConnectedApp[];
  /** Workflows about no kind of record: on a schedule, by hand, from another system. */
  readonly workflows: readonly WorkflowRow[];
  /** Rules of no app: the company's own tables that no record is linked to. */
  readonly rules: readonly RuleIndexEntry[];
  /** Workflows of apps that are turned off: nothing happens there that starts them, a schedule still does. */
  readonly paused: readonly WorkflowRow[];
}

export interface ConnectionSources {
  /** Where rules can stand; undefined when it is not known. */
  readonly places: RulePlaces | undefined;
  readonly catalog: Pick<AutomationCatalog, 'entities' | 'triggers' | 'modules'> | undefined;
  readonly rules: readonly RuleIndexEntry[];
  readonly workflows: readonly WorkflowRow[];
  readonly chains: readonly ApprovalChainEntry[];
}

type Draft<T> = { -readonly [K in keyof T]: T[K] extends readonly (infer U)[] ? U[] : T[K] };
type HappeningDraft = Draft<Happening>;

interface RecordDraft {
  readonly type: string;
  readonly title: string;
  readonly kept: boolean;
  readonly module: string;
  readonly moments: Map<string, HappeningDraft>;
  readonly actions: Map<string, HappeningDraft>;
  readonly rules: RuleIndexEntry[];
  readonly workflows: WorkflowRow[];
  readonly chains: ApprovalChainEntry[];
}

const NO_APP = 'General';
const NO_RECORD = 'Other events and actions';
/** The module of the tables a company makes for itself. */
const OWN_TABLES = 'custom';

const byTitle = (a: { readonly title: string }, b: { readonly title: string }) =>
  a.title.localeCompare(b.title);

/** The company's own first, then what is built in, then what nothing acts on. */
const rank = (record: ConnectedRecord) => (record.own > 0 ? 0 : record.rules.length > 0 ? 1 : 2);

/** A kind of record, rather than the rest of what an app does. */
export const isKindOfRecord = ({ type }: Pick<ConnectedRecord, 'type'>): boolean => type !== '';

function finished(id: string, draft: RecordDraft): ConnectedRecord {
  const moments = [...draft.moments.values()];
  const actions = [...draft.actions.values()];
  const placed = [...moments, ...actions].reduce(
    (sum, { rules, workflows }) => sum + rules.length + workflows.length,
    0,
  );
  return {
    id,
    type: draft.type,
    title: draft.title,
    kept: draft.kept,
    moments,
    actions,
    rules: draft.rules,
    workflows: draft.workflows,
    chains: draft.chains,
    own:
      placed + draft.rules.filter(isOwnRule).length + draft.workflows.length + draft.chains.length,
  };
}

/** Puts everything that acts by itself where it acts. */
export function connect(
  { places, catalog, rules, workflows, chains }: ConnectionSources,
  appTitle: (module: string) => string,
): Connections {
  const titleOf = (module: string) => (module ? appTitle(module) : NO_APP);
  const isOff = (module: string) => catalog?.modules[module] === false;
  const known = new Map<string, Pick<RecordDraft, 'type' | 'title' | 'module' | 'kept'>>();
  for (const { type, module, announced: kept = false } of catalog?.entities ?? [])
    known.set(type.toLowerCase(), { type, module, title: recordTitle(type), kept });
  for (const { type, title, module } of places?.records ?? [])
    known.set(type.toLowerCase(), { type, title, module, kept: false });

  const drafts = new Map<string, RecordDraft>();
  /** The record of a type, or the rest of an app for no type. `module` is used where the type says none. */
  const draftOf = (type: string, module: string): RecordDraft => {
    const record = known.get(type.toLowerCase());
    const home = record && !isOff(record.module) ? record.module : module;
    const id = type ? (record?.type ?? type) : `app:${titleOf(home)}`;
    const found = drafts.get(id);
    if (found) return found;
    const made: RecordDraft = {
      type: type ? id : '',
      title: type ? (record?.title ?? recordTitle(type)) : NO_RECORD,
      kept: record?.kept ?? false,
      module: home,
      moments: new Map(),
      actions: new Map(),
      rules: [],
      workflows: [],
      chains: [],
    };
    drafts.set(id, made);
    return made;
  };

  const put = (
    list: Map<string, HappeningDraft>,
    id: string,
    { when, ruleAt = '', startsOn = '' }: Partial<Happening> & Pick<Happening, 'when'>,
  ): HappeningDraft => {
    const found = list.get(id);
    if (found) return found;
    const made: HappeningDraft = { id, when, rules: [], workflows: [], ruleAt, startsOn };
    list.set(id, made);
    return made;
  };

  /** Where a workflow that starts on `event` belongs. */
  const announced = (event: string, entityType: string, module: string): HappeningDraft => {
    const type = recordTypeOfEvent(event) || entityType;
    const draft = draftOf(type, module);
    const moment = type ? momentOfEvent(event) : undefined;
    return put(
      draft.moments,
      moment ? `record.${draft.type.toLowerCase()}.${moment.moment}` : event,
      moment
        ? {
            when: startWords({ event: moment.event, entityType: draft.type }),
            startsOn: moment.event,
          }
        : { when: startWords({ event }), startsOn: event },
    );
  };

  for (const { type, module, moments } of places?.records ?? []) {
    const draft = draftOf(type, module);
    for (const { key, when } of moments)
      put(draft.moments, key, { when, ruleAt: key, startsOn: momentOfPlace(key)?.event ?? '' });
  }
  for (const { key, when, module, record } of places?.actions ?? [])
    put(draftOf(record, module).actions, key, { when, ruleAt: key });
  for (const { type, module, moduleEnabled, ...can } of catalog?.entities ?? [])
    if (moduleEnabled && (can.announced || (!places && (can.creatable || can.updatable))))
      draftOf(type, module);

  const events = new Set<string>();
  for (const { category, eventName = '', module = '', moduleEnabled } of catalog?.triggers ?? []) {
    if (category !== 'erp' || startKindOf(eventName) !== 'event') continue;
    events.add(eventName);
    if (moduleEnabled) announced(eventName, '', module);
  }

  const loose: WorkflowRow[] = [];
  const paused: WorkflowRow[] = [];
  for (const workflow of workflows) {
    const { trigger, recordType, module } = workflow;
    if (isOff(module)) {
      paused.push(workflow);
      continue;
    }
    const kind = startKindOf(trigger);
    const onEvent =
      (kind === 'record' && recordType !== '') ||
      events.has(trigger) ||
      recordTypeOfEvent(trigger) !== '';
    const linked = taggedEntities(workflow.tags).filter(
      (type) => !isOff(known.get(type.toLowerCase())?.module ?? ''),
    );
    if (onEvent) announced(trigger, recordType, module).workflows.push(workflow);
    for (const type of linked)
      if (!onEvent || type.toLowerCase() !== recordType.toLowerCase())
        draftOf(type, module).workflows.push(workflow);
    if (!onEvent && linked.length === 0) loose.push(workflow);
  }

  const standing = new Map(
    [...drafts.values()].flatMap(({ moments, actions }) => [...moments, ...actions]),
  );
  const ownTables: RuleIndexEntry[] = [];
  for (const rule of rules) {
    if (isOff(rule.module)) continue;
    const moment = momentOfPlace(rule.key);
    const [about = ''] = moment ? rule.key.split('.').slice(1) : rule.entities;
    const place =
      standing.get(rule.key) ??
      (rule.when && isOwnRule(rule)
        ? put(
            moment ? draftOf(about, rule.module).moments : draftOf(about, rule.module).actions,
            rule.key,
            { when: rule.when, startsOn: moment?.event ?? '' },
          )
        : undefined);
    if (place) {
      place.rules.push(rule);
      place.ruleAt = '';
      continue;
    }
    const types = rule.entities.filter(
      (type) => !isOff(known.get(type.toLowerCase())?.module ?? ''),
    );
    for (const type of types) draftOf(type, rule.module).rules.push(rule);
    if (types.length > 0) continue;
    if (rule.module && rule.module !== OWN_TABLES) draftOf('', rule.module).rules.push(rule);
    else ownTables.push(rule);
  }

  for (const chain of chains) {
    const type = approvedRecord(chain.recordType) ?? '';
    if (type && !isOff(known.get(type.toLowerCase())?.module ?? ''))
      draftOf(type, '').chains.push(chain);
  }

  const byApp = new Map<string, { modules: Set<string>; records: ConnectedRecord[] }>();
  for (const [id, draft] of drafts) {
    const title = titleOf(draft.module);
    const app = byApp.get(title) ?? { modules: new Set(), records: [] };
    app.modules.add(draft.module);
    app.records.push(finished(id, draft));
    byApp.set(title, app);
  }
  const apps = [...byApp].map(([title, { modules, records }]) => ({
    title,
    modules: [...modules],
    records: records.sort(
      (a, b) =>
        rank(a) - rank(b) || Number(isKindOfRecord(b)) - Number(isKindOfRecord(a)) || byTitle(a, b),
    ),
    used: records.filter((record) => rank(record) < 2).length,
  }));
  return {
    apps: apps.sort(
      (a, b) =>
        Math.min(...a.records.map(rank)) - Math.min(...b.records.map(rank)) || byTitle(a, b),
    ),
    workflows: loose,
    rules: ownTables,
    paused,
  };
}

/** A record the search lets through, and what in it matched when its own name did not. */
export interface FoundRecord {
  readonly record: ConnectedRecord;
  readonly found: readonly string[];
}

export interface FoundApp {
  readonly app: ConnectedApp;
  readonly records: readonly FoundRecord[];
}

const names = (record: ConnectedRecord): readonly (readonly string[])[] => [
  ...[...record.moments, ...record.actions].flatMap(({ when, rules, workflows }) => [
    [when],
    ...rules.map((rule) => [rule.title, when]),
    ...workflows.map((workflow) => [workflow.name, when]),
  ]),
  ...record.rules.map((rule) => [rule.title]),
  ...record.workflows.map((workflow) => [workflow.name, workflow.starts]),
  ...record.chains.map((chain) => [chain.name]),
];

/** The records whose name, app, moments or automations match the search; those of one app with `module`. */
export function findConnections(
  apps: readonly ConnectedApp[],
  query: string,
  isShown: (app: ConnectedApp) => boolean = () => true,
): FoundApp[] {
  const matches = matchTerms(query);
  return apps.filter(isShown).flatMap((app) => {
    const records = app.records.flatMap((record): FoundRecord[] => {
      if (matches(app.title, record.title)) return [{ record, found: [] }];
      const found = names(record)
        .filter((words) => matches(app.title, record.title, ...words))
        .map(([name = '']) => name);
      return found.length > 0 ? [{ record, found: [...new Set(found)] }] : [];
    });
    return records.length > 0 ? [{ app, records }] : [];
  });
}
