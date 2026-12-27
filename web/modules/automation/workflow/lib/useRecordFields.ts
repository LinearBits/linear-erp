import { erpRequest } from '@erp-platform/api/client';
import { unwrapData } from '@erp-platform/api/http';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { parseRecordFields, type RecordField } from './recordFields';
import { tenantPath } from './workflowApi';

export const RECORD_FIELDS_KEY = 'workflow:record-fields:';

export async function fetchRecordFields(
  entityType: string,
  signal?: AbortSignal,
): Promise<RecordField[]> {
  return parseRecordFields(
    unwrapData(
      await erpRequest(tenantPath(`/record-fields/${encodeURIComponent(entityType)}`), { signal }),
    ),
  );
}

/** The fields of one record type; nothing is read without one. */
export function useRecordFields(entityType: string) {
  return useErpResource(entityType ? `${RECORD_FIELDS_KEY}${entityType}` : null, (signal) =>
    fetchRecordFields(entityType, signal),
  );
}

/** The fields of several record types by type. A type whose fields did not load is left out. */
export function useFieldsByType(entityTypes: readonly string[]) {
  const types = [...new Set(entityTypes)].sort();
  return useErpResource(
    types.length > 0 ? `${RECORD_FIELDS_KEY}by-type:${types.join(',')}` : null,
    async (signal): Promise<Readonly<Record<string, readonly RecordField[]>>> => {
      const reads = await Promise.allSettled(types.map((type) => fetchRecordFields(type, signal)));
      return Object.fromEntries(
        reads.flatMap((read, i) => (read.status === 'fulfilled' ? [[types[i]!, read.value]] : [])),
      );
    },
    { keepPrevious: 'workflow:record-fields' },
  );
}
