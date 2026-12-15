import { cn, INPUT_CLS } from '@linearbits/sdk/ui';
import type { WorkflowNodeData } from '../lib/types';

/** Writes a change into the selected step's node data. */
export type Patch = (patch: Partial<WorkflowNodeData>) => void;

export const SELECT_CLS = cn(INPUT_CLS, 'erp-select');
export const MONO_CLS = 'font-mono text-[length:var(--fs-xs,12px)]';
