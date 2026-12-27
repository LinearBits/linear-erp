import { canvasGraphToBackend, createWorkflowNode } from './graph';
import { withRecordType } from './recordTags';
import { startKindOf, type StartSettings } from './startEvents';
import { MANUAL_EVENT, RECORD_TYPE_EVENTS } from './stepKinds';
import type { BackendGraph } from './types';

/** What a new workflow is stored with, from how it starts. */

/** The start a new workflow is opened with, from the event and the kind of record that were chosen before it. */
export function newStart(event: string, entityType: string): StartSettings {
  const chosen = event || 'entity.created';
  return RECORD_TYPE_EVENTS.has(chosen) && entityType
    ? { event: chosen, entityType }
    : { event: chosen };
}

/** Why a workflow cannot start this way yet; empty when it can. */
export const startProblem = (start: StartSettings): string =>
  startKindOf(start.event) === 'event' && !start.event?.trim()
    ? 'Choose what has to happen for it to start.'
    : '';

/** Its start alone, and the kind of record people start it for. */
export function newWorkflow(
  start: StartSettings,
  manualRecordType: string,
): { readonly graph: BackendGraph; readonly tags: readonly string[] } {
  const trigger = createWorkflowNode('trigger', { x: 0, y: 0 }, start);
  const recordType = start.event === MANUAL_EVENT ? manualRecordType : '';
  return {
    graph: canvasGraphToBackend({ nodes: [trigger], edges: [] }),
    tags: recordType ? withRecordType([], recordType) : [],
  };
}
