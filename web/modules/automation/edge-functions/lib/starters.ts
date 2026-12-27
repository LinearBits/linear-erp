import { OPERATIONS_STARTERS } from './startersOperations';
import { SELLING_STARTERS } from './startersSelling';
import type { StarterDefinition } from './starterTypes';

/**
 * Ready functions. Each works only on the input it is given: no network, no
 * stored records, no secrets. Every one states the result its sample gives,
 * and a test runs the code to hold it to that.
 */
export const STARTER_DEFINITIONS: readonly StarterDefinition[] = [
  ...SELLING_STARTERS,
  ...OPERATIONS_STARTERS,
];
