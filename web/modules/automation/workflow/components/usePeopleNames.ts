import { useMemo } from 'react';
import { readLabelsOnly, useRefLabels } from '@erp/hooks/useRefLabels';
import type { ErpEntityField } from '@erp/kit/entity';

const PERSON: readonly ErpEntityField[] = [
  { key: 'person', label: 'Person', type: 'ref', refEntity: 'User' },
];

/** The names of people the server tells by id; one the viewer may not see is left out. */
export function usePeopleNames(ids: readonly (string | undefined)[]): ReadonlyMap<string, string> {
  const wanted = [...new Set(ids.filter((id): id is string => Boolean(id)))].join(' ');
  const rows = useMemo(
    () => (wanted ? wanted.split(' ').map((id) => ({ id, person: id })) : []),
    [wanted],
  );
  const labels = useRefLabels(PERSON, rows);
  return useMemo(() => readLabelsOnly(labels), [labels]);
}
