import { gatherCustomFields } from '@erp-platform/api/customFields';
import { recordTypeOfStart, tellsMoreThanRecord } from './eventPayloads';
import type { StartSettings } from './startEvents';
import { MANUAL_EVENT, STATUS_CHANGE_EVENT } from './stepKinds';
import { text } from './value';

/** The record a run that a person starts is about, and how the run is told. */

/** What `POST /workflows/{id}/execute` takes with the start: the record, or an event with one. */
export interface RunStart {
  readonly entityType?: string;
  readonly entityId?: string;
  readonly parameters?: Readonly<Record<string, unknown>>;
}

/** The kind of record a run of this start is about; empty when it is about none, or about any. */
export const subjectOf = (start: StartSettings, manualRecordType: string): string =>
  start.event === MANUAL_EVENT ? manualRecordType : recordTypeOfStart(start);

/** Some of what the start reads only comes with the real event, and is empty in a test. */
export const hasEventOnlyValues = (start: StartSettings): boolean =>
  tellsMoreThanRecord(start.event ?? '');

/**
 * What a test run starts with: the record as a person would start it for, or
 * the event the workflow waits for, as if it had just happened to the record.
 */
export function testStart(
  start: StartSettings,
  entityType: string,
  row: Readonly<Record<string, unknown>>,
): RunStart {
  const entityId = text(row['id']);
  if (start.event === MANUAL_EVENT) return { entityType, entityId };
  const status = start.toStatus?.trim() || text(row['status']);
  return {
    parameters: {
      _test_trigger: {
        kind: 'erp_event',
        eventType: start.event,
        entityId,
        payload: {
          ...gatherCustomFields(row),
          entity_type: entityType,
          ...(start.event === STATUS_CHANGE_EVENT && status
            ? { status, new_status: status, old_status: text(row['status']) }
            : {}),
        },
      },
    },
  };
}
