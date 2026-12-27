import type { RecordPlace } from '@erp/components/automationIndex';
import { triggerWords } from '@erp/components/automationWords';
import { humanize } from '@erp/kit/entity';
import type { Choice } from '../components/ChoicePicker';
import type { CatalogTrigger } from './automationCatalog';
import { aRecord, optionText } from './recordFields';
import { readSchedule, scheduleWords } from './schedules';
import {
  isScheduleEvent,
  MANUAL_EVENT,
  RECORD_TYPE_EVENTS,
  STATUS_CHANGE_EVENT,
  TRIGGER_EVENTS,
  WEBHOOK_EVENT,
} from './stepKinds';
import type { WorkflowNodeData } from './types';

/** How a workflow starts, as somebody chooses and reads it. */

export type StartSettings = Pick<
  WorkflowNodeData,
  'event' | 'entityType' | 'toStatus' | 'cron' | 'cronTimezone'
>;

export type StartKind = 'record' | 'event' | 'schedule' | 'manual' | 'webhook';

export const START_KINDS: readonly { readonly value: StartKind; readonly label: string }[] = [
  { value: 'record', label: 'When a record changes' },
  { value: 'event', label: 'When something happens in an app' },
  { value: 'schedule', label: 'On a schedule' },
  { value: 'manual', label: 'When somebody starts it' },
  { value: 'webhook', label: 'When another system calls it' },
];

/** What the list of workflows calls a schedule and a call, whichever they are. */
const LISTED_SCHEDULE = 'scheduled';
const LISTED_CALL = 'http_webhook';

export function startKindOf(event: string | undefined): StartKind {
  const name = event?.trim() ?? '';
  if (RECORD_TYPE_EVENTS.has(name)) return 'record';
  if (name === LISTED_SCHEDULE || isScheduleEvent(name)) return 'schedule';
  if (name === MANUAL_EVENT) return 'manual';
  return name === LISTED_CALL || name === WEBHOOK_EVENT ? 'webhook' : 'event';
}

/** What can happen to a record: the event, how it reads, and the moment a rule knows it by. */
const RECORD_MOMENTS = [
  { event: 'entity.created', moment: 'create', words: 'is created' },
  { event: 'entity.updated', moment: 'update', words: 'is changed' },
  { event: STATUS_CHANGE_EVENT, moment: 'status', words: 'moves to another status' },
  { event: 'entity.archived', moment: 'archive', words: 'is archived' },
  { event: 'entity.restored', moment: 'restore', words: 'is brought back from the archive' },
  { event: 'entity.voided', moment: 'void', words: 'is voided' },
  { event: 'entity.deleted', moment: 'delete', words: 'is deleted' },
] as const;

/**
 * What can happen to records of a type. `place` lists the moments the type
 * has; without it, or for a type it does not list, every moment is offered.
 */
export function recordMoments(place: Pick<RecordPlace, 'moments'> | undefined, current: string) {
  const known = place?.moments.map(({ key }) => key.slice(key.lastIndexOf('.') + 1));
  return RECORD_MOMENTS.filter(
    ({ event, moment }) => !known?.length || known.includes(moment) || event === current,
  );
}

const TOLD: ReadonlySet<string> = new Set(['create', 'update', 'status', 'delete']);

/** The same for records an app keeps to itself: no place lists them, and it tells no more of them than this. */
export const keptMoments = (hasStatus: boolean, current: string) =>
  RECORD_MOMENTS.filter(
    ({ event, moment }) =>
      event === current || (TOLD.has(moment) && (moment !== 'status' || hasStatus)),
  );

export type RecordMoment = (typeof RECORD_MOMENTS)[number];

/** The moment a rule on a record stands at, from its key: `record.salesorder.create`. */
export const momentOfPlace = (key: string): RecordMoment | undefined =>
  RECORD_MOMENTS.find(({ moment }) => key.startsWith('record.') && key.endsWith(`.${moment}`));

/** The moment of its record an event announces: `invoice.created` is when an invoice is created. */
export function momentOfEvent(event: string): RecordMoment | undefined {
  const name = event.trim().toLowerCase();
  // About a product, but it is the stock that changed.
  if (name === 'stock.updated') return undefined;
  const happened = name.slice(name.lastIndexOf('.') + 1);
  return RECORD_MOMENTS.find((moment) => moment.event === `entity.${happened}`);
}

/** What an ERP event is called where it is chosen: "Invoice paid". */
export function eventLabel(event: string): string {
  return (
    TRIGGER_EVENTS.find((known) => known.value === event)?.label ??
    humanize(event.replaceAll(/[._]+/g, ' ').replace(/^pos /, 'POS '))
  );
}

/** The events of the apps, those of apps that are turned off last. */
export function eventChoices(
  triggers: readonly CatalogTrigger[],
  moduleTitle: (code: string) => string,
): readonly Choice[] {
  return triggers
    .flatMap(({ category, eventName, module, moduleEnabled }) =>
      category === 'erp' && eventName && startKindOf(eventName) === 'event'
        ? [
            {
              value: eventName,
              label: eventLabel(eventName),
              group: module ? moduleTitle(module) : 'General',
              off: !moduleEnabled,
              ...(moduleEnabled ? {} : { note: 'app turned off' }),
            },
          ]
        : [],
    )
    .sort(
      (a, b) =>
        Number(a.off) - Number(b.off) ||
        a.group.localeCompare(b.group) ||
        a.label.localeCompare(b.label),
    )
    .map(({ off: _off, ...choice }) => choice);
}

/** What starts a workflow: "When a sales order moves to Confirmed", "Every day at 08:00". */
export function startWords(start: StartSettings): string {
  const event = start.event?.trim() ?? '';
  if (!event) return 'Choose how it starts';
  if (isScheduleEvent(event)) return scheduleWords(readSchedule(start));
  const entity = start.entityType?.trim() ?? '';
  const toStatus = start.toStatus?.trim() ?? '';
  if (event === STATUS_CHANGE_EVENT && toStatus)
    return `When ${entity ? aRecord(entity) : 'a record'} moves to ${optionText(toStatus)}`;
  return triggerWords(event, entity || undefined);
}
