import { createContext } from 'react';
import type { RefusingRule } from '@erp-platform/api/ruleRefusal';

export interface RefusalLink extends RefusingRule {
  /** Where the rule opens. */
  readonly to: string;
}

/** Finds the rule whose refusal a message shows; null where, or for whom, there is none to open. */
export const RuleRefusalContext = createContext<((message: string) => RefusalLink | null) | null>(
  null,
);
