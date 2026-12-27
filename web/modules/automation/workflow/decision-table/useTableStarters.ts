import { useTemplateGalleryActions, useTemplateLibrary } from '@/lib/templates';
import type { TemplateDefinition } from '@linearbits/shared/templates';
import type { DecisionTableDoc } from './model';
import { DECISION_TABLE_STARTERS, STARTER_CATEGORIES } from './starters';

export interface TableStarterPayload {
  readonly doc: DecisionTableDoc;
  /** The scenario to try the table with, as JSON text. */
  readonly scenario: string;
}

export type TableStarter = TemplateDefinition<TableStarterPayload>;

const BUILT_IN: readonly TableStarter[] = DECISION_TABLE_STARTERS.map((starter) => ({
  id: starter.id,
  title: starter.name,
  description: starter.description,
  category: starter.category,
  payload: { doc: starter.doc, scenario: JSON.stringify(starter.sampleInput, null, 2) },
}));

/** The ready decision tables and the person's own. */
export function useTableStarters() {
  const view = useTemplateLibrary<TableStarterPayload>('erp', 'decision-tables', BUILT_IN);
  const gallery = useTemplateGalleryActions(view);
  return { view, gallery: { ...gallery, categories: STARTER_CATEGORIES } };
}
