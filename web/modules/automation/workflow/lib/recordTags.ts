import { recordTypeOfEvent } from './eventPayloads';
import { strings } from './value';

/** The kinds of record a workflow or a rule is linked to, kept among its tags as `entity:SalesOrder`. */

const ENTITY_TAG = 'entity:';

/** The record types in a list of tags: `entity:SalesOrder`, or one record of the type. */
export function taggedEntities(tags: unknown): string[] {
  const types = strings(tags)
    .filter((tag) => tag.startsWith(ENTITY_TAG))
    .map((tag) => tag.slice(ENTITY_TAG.length).split(':')[0] ?? '');
  return [...new Set(types.filter(Boolean))];
}

const namesAType = (tag: string) => tag.startsWith(ENTITY_TAG) && tag.split(':').length === 2;

/** The tags with `entityType` as the one kind of record they name, or with none. Links to single records stay. */
export function withRecordType(tags: readonly string[], entityType: string): string[] {
  const kept = tags.filter((tag) => !namesAType(tag));
  return entityType ? [...kept, `${ENTITY_TAG}${entityType}`] : kept;
}

/** The kind of record a workflow is about: the one its start names, else the first it is linked to. */
export function recordTypeOfWorkflow(workflow: {
  readonly trigger: string;
  readonly triggerEntityType: string;
  readonly tags: readonly string[];
}): string {
  return (
    recordTypeOfEvent(workflow.trigger) ||
    workflow.triggerEntityType ||
    (taggedEntities(workflow.tags)[0] ?? '')
  );
}
