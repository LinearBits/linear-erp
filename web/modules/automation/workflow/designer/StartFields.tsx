import { useMemo } from 'react';
import { Btn, Field, Hint, TextInput } from '@linearbits/sdk/ui';
import { fetchRulePlaces, sameRecordType } from '@erp/components/automationIndex';
import { LoadFailed } from '@erp/components/CommerceBlocks';
import { useModuleTitle } from '@erp/components/registryContext';
import { useErpCan } from '@erp/hooks/useErpSession';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { entityNoun, humanize } from '@erp/kit/entity';
import { pluralNoun } from '@erp/kit/actionRules';
import { isKeptType, useAutomationCatalog } from '../lib/automationCatalog';
import { findField, optionText } from '../lib/recordFields';
import {
  eventChoices,
  eventLabel,
  keptMoments,
  recordMoments,
  START_KINDS,
  startKindOf,
  type StartKind,
  type StartSettings,
} from '../lib/startEvents';
import {
  CUSTOM_CRON_EVENT,
  MANUAL_EVENT,
  STATUS_CHANGE_EVENT,
  WEBHOOK_EVENT,
} from '../lib/stepKinds';
import { useRecordFields } from '../lib/useRecordFields';
import { ChoicePicker } from '../components/ChoicePicker';
import { CalledStart, type CalledWorkflow } from './CalledStart';
import { EntityTypePicker } from './EntityTypePicker';
import { SELECT_CLS } from './fieldKit';
import { ScheduleFields } from './ScheduleFields';

export interface StartFieldsProps {
  readonly start: StartSettings;
  readonly onStart: (patch: StartSettings) => void;
  /** The kind of record a workflow started by hand is for; it is kept with the workflow, not in the step. */
  readonly manualRecordType: string;
  readonly onManualRecordType: (entityType: string) => void;
  /** Adds the step that looks up the record a person starts it for; absent once one does. */
  readonly onLookUp?: (() => void) | undefined;
  /** What another system calls; absent while the workflow is not stored. */
  readonly called?: (CalledWorkflow & { readonly stepId: string }) | undefined;
}

const FIRST_OF: Readonly<Record<StartKind, StartSettings>> = {
  record: { event: 'entity.created' },
  event: { event: '' },
  schedule: { event: CUSTOM_CRON_EVENT, cron: '0 8 * * *' },
  manual: { event: MANUAL_EVENT },
  webhook: { event: WEBHOOK_EVENT },
};

export const PLACES_KEY = 'workflow:rule-places';

/** What a workflow started by hand is for, and the step its other steps read the record from. */
function ManualStart({
  manualRecordType,
  onManualRecordType,
  onLookUp,
}: Omit<StartFieldsProps, 'start' | 'onStart' | 'called'>) {
  const noun = manualRecordType && entityNoun(manualRecordType);
  return (
    <>
      <EntityTypePicker
        label="For which kind of record"
        value={manualRecordType}
        capability="any"
        allowEmpty
        emptyLabel="Without a record"
        hint={
          noun
            ? `People start it from the automations of a certain ${noun}.`
            : 'People start it from the list of workflows.'
        }
        onValue={onManualRecordType}
      />
      {noun && onLookUp && (
        <>
          <Hint>
            The run knows which {noun} it is for. To use the fields of the {noun}, a step has to
            look it up first.
          </Hint>
          <Btn variant="ghost" onClick={onLookUp}>
            Add that step
          </Btn>
        </>
      )}
    </>
  );
}

function StatusField({ start, onStart }: Pick<StartFieldsProps, 'start' | 'onStart'>) {
  const entity = start.entityType?.trim() ?? '';
  const toStatus = start.toStatus ?? '';
  const fields = useRecordFields(entity);
  const statuses = findField(fields.data, 'status')?.options ?? [];
  const set = (status: string) => onStart({ toStatus: status || undefined });
  const known = !toStatus || statuses.includes(toStatus);
  if (statuses.length === 0)
    return (
      <Field label="To which status" hint="Any status when empty.">
        <TextInput
          value={toStatus}
          placeholder="Any status"
          onChange={(e) => set(e.target.value)}
        />
      </Field>
    );
  return (
    <Field
      label="To which status"
      error={
        known
          ? undefined
          : `${humanize(pluralNoun(entityNoun(entity)))} never have the status “${toStatus}”, so this would not start. Choose one of the list.`
      }
    >
      <select className={SELECT_CLS} value={toStatus} onChange={(e) => set(e.target.value)}>
        <option value="">Any status</option>
        {!known && <option value={toStatus}>{toStatus}</option>}
        {statuses.map((status) => (
          <option key={status} value={status}>
            {optionText(status)}
          </option>
        ))}
      </select>
    </Field>
  );
}

function RecordStart({ start, onStart }: Pick<StartFieldsProps, 'start' | 'onStart'>) {
  const can = useErpCan();
  const catalog = useAutomationCatalog();
  const places = useErpResource(can('workflowlogic:view') ? PLACES_KEY : null, fetchRulePlaces);
  const entity = start.entityType?.trim() ?? '';
  const event = start.event ?? '';
  const kept = isKeptType(catalog.data?.entities, entity);
  const fields = useRecordFields(kept ? entity : '');
  const moments = kept
    ? keptMoments(findField(fields.data, 'status') !== undefined, event)
    : recordMoments(
        places.data?.records.find((record) => sameRecordType(record.type, entity)),
        event,
      );
  return (
    <>
      <EntityTypePicker
        label="Kind of record"
        value={entity}
        capability="start"
        allowEmpty
        emptyLabel="Any kind of record"
        // Another kind of record has other statuses.
        onValue={(entityType) => onStart({ entityType, toStatus: undefined })}
      />
      <Field label="Starts when it">
        <select
          className={SELECT_CLS}
          value={event}
          onChange={(e) => onStart({ event: e.target.value })}
        >
          {moments.map((moment) => (
            <option key={moment.event} value={moment.event}>
              {moment.words}
            </option>
          ))}
        </select>
      </Field>
      {event === STATUS_CHANGE_EVENT && <StatusField start={start} onStart={onStart} />}
    </>
  );
}

function EventStart({ start, onStart }: Pick<StartFieldsProps, 'start' | 'onStart'>) {
  const catalog = useAutomationCatalog();
  const moduleTitle = useModuleTitle();
  const event = start.event?.trim() ?? '';
  const triggers = catalog.data?.triggers;
  const choices = useMemo(() => eventChoices(triggers ?? [], moduleTitle), [moduleTitle, triggers]);
  const chosen = triggers?.find((trigger) => trigger.eventName === event);
  const setEvent = (next: string) => onStart({ event: next });
  return (
    <>
      <Field
        label="What happens"
        error={
          chosen && !chosen.moduleEnabled && chosen.module
            ? `The ${moduleTitle(chosen.module)} app is turned off, so this does not happen here.`
            : undefined
        }
        hint={
          event && triggers && !chosen
            ? 'This event is not on the list of the apps. It starts the workflow only if an app sends it under this name.'
            : undefined
        }
      >
        <ChoicePicker
          label="What happens"
          placeholder={
            triggers || catalog.error
              ? 'Search, such as “invoice paid”'
              : 'Loading what can happen…'
          }
          value={event}
          unknownLabel={eventLabel(event)}
          choices={choices}
          onChange={setEvent}
          onType={setEvent}
          typeLabel={(text) => `Another event, named “${text}”`}
        />
      </Field>
      {catalog.error && !triggers && (
        <LoadFailed quiet what="the list of events" onRetry={catalog.reload} />
      )}
    </>
  );
}

/** How a workflow starts: a record that changes, an event of an app, a schedule, a person or another system. */
export function StartFields(props: StartFieldsProps) {
  const { start, onStart, manualRecordType, onManualRecordType, onLookUp, called } = props;
  const catalog = useAutomationCatalog();
  const kind = startKindOf(start.event);
  /** Another way to start keeps the kind of record the workflow is about. */
  const setKind = (next: StartKind) => {
    const entityType = start.entityType?.trim() || manualRecordType;
    onStart({
      ...FIRST_OF[next],
      ...(next === 'record' && entityType ? { entityType } : {}),
    });
    if (next === 'manual')
      onManualRecordType(isKeptType(catalog.data?.entities, entityType) ? '' : entityType);
    else if (kind === 'manual' && manualRecordType) onManualRecordType('');
  };
  return (
    <>
      <Field label="Starts">
        <select
          className={SELECT_CLS}
          value={kind}
          onChange={(e) => setKind(e.target.value as StartKind)}
        >
          {START_KINDS.map((option) => (
            <option key={option.value} value={option.value}>
              {option.label}
            </option>
          ))}
        </select>
      </Field>
      {kind === 'record' && <RecordStart start={start} onStart={onStart} />}
      {kind === 'event' && <EventStart start={start} onStart={onStart} />}
      {kind === 'schedule' && <ScheduleFields start={start} onStart={onStart} />}
      {kind === 'manual' && (
        <ManualStart
          manualRecordType={manualRecordType}
          onManualRecordType={onManualRecordType}
          onLookUp={onLookUp}
        />
      )}
      {kind === 'webhook' &&
        (called ? (
          <CalledStart {...called} />
        ) : (
          <Hint>
            Another system calls an address of this workflow. Once the workflow is made, its first
            step shows the address and makes the secret the calls are signed with.
          </Hint>
        ))}
    </>
  );
}
