import { useMemo } from 'react';
import { readLabelsOnly, useRefLabels } from '@erp/hooks/useRefLabels';
import type { ErpEntityField, ErpRecord } from '@erp/kit/entity';
import type { RuleVocabulary } from '../lib/ruleFields';
import type { DecisionTableDoc } from './model';
import { recordIdsIn, type RecordNames } from './words';

/** A record named by its id, and its type. */
export interface NamedRecord {
  readonly entity: string;
  readonly id: string;
}

/** The names of records known by their id: a customer, a warehouse, a price list. */
export function useNamesOf(named: readonly NamedRecord[]): RecordNames {
  const { fields, rows } = useMemo(
    () => ({
      fields: [...new Set(named.map(({ entity }) => entity))].map((entity): ErpEntityField => ({
        key: entity,
        label: entity,
        type: 'ref',
        refEntity: entity,
      })),
      rows: named.map(({ entity, id }): ErpRecord => ({ id, [entity]: id })),
    }),
    [named],
  );
  const labels = useRefLabels(fields, rows);
  return useMemo(() => readLabelsOnly(labels), [labels]);
}

/** The names of the records a table names. */
export function useRecordNames(doc: DecisionTableDoc, words: RuleVocabulary): RecordNames {
  return useNamesOf(useMemo(() => recordIdsIn(doc, words), [doc, words]));
}
