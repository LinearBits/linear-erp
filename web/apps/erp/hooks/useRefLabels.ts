import { useMemo } from 'react';
import { labelFields, pickRecordLabel, type ErpEntityField, type ErpRecord } from '@erp/kit/entity';
import { canViewEntityWithParents } from '@erp/platform/parentPermissions';
import { fetchEntitiesById } from '@erp-platform/api/client';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { erpPermissionGate, useErpBootstrap, useErpSession } from './useErpSession';

const REF_BATCH_SIZE = 100;

export function refLabelPlan(fields: readonly ErpEntityField[], rows: readonly ErpRecord[]) {
  const wanted = new Map<string, Set<string>>();
  for (const field of fields) {
    if (field.type !== 'ref' || !field.refEntity) continue;
    for (const row of rows) {
      const id = row[field.key];
      if (typeof id !== 'string' || !id) continue;
      let ids = wanted.get(field.refEntity);
      if (!ids) wanted.set(field.refEntity, (ids = new Set()));
      ids.add(id);
    }
  }
  return [...wanted.entries()]
    .map(([entity, ids]) => [entity, [...ids].sort()] as const)
    .sort(([a], [b]) => a.localeCompare(b));
}

/**
 * Shown for an id the viewer's read didn't return: the record was deleted, or
 * sits outside what this viewer may see. Never written into exports.
 */
export const UNAVAILABLE_LABEL = 'Not available';

/** Real labels only: drops the placeholder for records that couldn't be read. */
export function readLabelsOnly(labels: ReadonlyMap<string, string>): Map<string, string> {
  return new Map([...labels].filter(([, label]) => label !== UNAVAILABLE_LABEL));
}

/** A refusal (no access to the referenced records) is final; anything else may pass on a retry. */
function isRefusal(err: unknown): boolean {
  const status = (err as { status?: unknown } | null)?.status;
  return typeof status === 'number' && status >= 400 && status < 500;
}

/**
 * Labels of the records `plan` names. A referenced type the viewer may not
 * read is left unlabelled; a failed read is tried once more and then rejects,
 * so a network blip is never kept as "these records have no labels".
 */
export async function loadRefLabels(
  plan: ReturnType<typeof refLabelPlan>,
  signal?: AbortSignal,
): Promise<ReadonlyMap<string, string>> {
  const labels = new Map<string, string>();
  await Promise.all(
    plan.map(async ([entity, ids]) => {
      for (let offset = 0; offset < ids.length; offset += REF_BATCH_SIZE) {
        const batch = ids.slice(offset, offset + REF_BATCH_SIZE);
        const read = () => fetchEntitiesById(entity, batch, signal, labelFields(entity));
        const records = await read()
          .catch((err: unknown) => (isRefusal(err) || signal?.aborted ? null : read()))
          .catch((err: unknown) => {
            if (isRefusal(err) || signal?.aborted) return null;
            throw err;
          });
        if (signal?.aborted || !records) return;
        for (const record of records) {
          if (typeof record.id === 'string') labels.set(record.id, pickRecordLabel(record));
        }
        for (const id of batch) if (!labels.has(id)) labels.set(id, UNAVAILABLE_LABEL);
      }
    }),
  );
  return labels;
}

export function useRefLabels(
  fields: readonly ErpEntityField[],
  rows: readonly ErpRecord[],
): ReadonlyMap<string, string> {
  const session = useErpSession();
  const bootstrap = useErpBootstrap();
  const gate = erpPermissionGate(session, bootstrap.data);
  const plan = refLabelPlan(fields, rows);
  const planKey = plan.length ? JSON.stringify(plan) : '';
  const emptyLabels = useMemo<ReadonlyMap<string, string>>(() => new Map(), []);
  const { allowedPlan, allowedKey, deniedLabels } = useMemo(() => {
    if (!planKey) {
      return {
        allowedPlan: [] as typeof plan,
        allowedKey: null as string | null,
        deniedLabels: emptyLabels,
      };
    }
    const parsed = JSON.parse(planKey) as [string, string[]][];
    if (gate === 'none') {
      return {
        allowedPlan: [] as typeof plan,
        allowedKey: null as string | null,
        deniedLabels: emptyLabels,
      };
    }
    if (gate === 'all') {
      return { allowedPlan: parsed, allowedKey: `refs:${planKey}`, deniedLabels: emptyLabels };
    }
    const allowed: (typeof plan)[number][] = [];
    let denied: Map<string, string> | null = null;
    for (const entry of parsed) {
      const [entity, ids] = entry;
      if (canViewEntityWithParents(gate, entity)) {
        allowed.push(entry);
      } else {
        denied ??= new Map();
        for (const id of ids) denied.set(id, UNAVAILABLE_LABEL);
      }
    }
    return {
      allowedPlan: allowed,
      allowedKey: allowed.length ? `refs:${JSON.stringify(allowed)}` : null,
      deniedLabels: denied ?? emptyLabels,
    };
  }, [emptyLabels, gate, planKey]);
  const { data } = useErpResource(allowedKey, (signal) => loadRefLabels(allowedPlan, signal));
  return useMemo(() => {
    if (deniedLabels.size === 0) return data ?? emptyLabels;
    if (!data || data.size === 0) return deniedLabels;
    return new Map([...deniedLabels, ...data]);
  }, [data, deniedLabels, emptyLabels]);
}
