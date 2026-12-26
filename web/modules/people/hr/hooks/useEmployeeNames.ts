import { useCallback, useMemo } from 'react';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { loadEmployeeNames } from '../lib/data';
import type { Person } from '../lib/people';

export function useEmployeeNames(
  people: readonly Pick<Person, 'id' | 'name'>[],
  employeeIds: readonly string[],
  enabled = true,
) {
  const currentNames = useMemo(() => new Map(people.map((p) => [p.id, p.name])), [people]);
  const missingIds = useMemo(
    () => [...new Set(employeeIds)].filter((id) => id && !currentNames.has(id)).sort(),
    [employeeIds, currentNames],
  );
  const former = useErpResource(
    enabled && missingIds.length ? `entity:Employee:hr-names:${missingIds.join(',')}` : null,
    (signal) => loadEmployeeNames(missingIds, signal),
  );
  const nameOf = useCallback(
    (id: string) => currentNames.get(id) ?? former.data?.get(id) ?? 'Former employee',
    [currentNames, former.data],
  );
  return { missingIds, nameOf };
}
