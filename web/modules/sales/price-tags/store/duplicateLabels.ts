import { useProjectStore } from './projectStore';

/** Copies each design beside itself, as one history entry however many there are. */
export function duplicateLabels(nodeIds: readonly string[]): void {
  const batch = crypto.randomUUID();
  for (const nodeId of nodeIds) {
    useProjectStore.getState().duplicateLabel(nodeId, `duplicate-labels:${batch}`);
  }
}
