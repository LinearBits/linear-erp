import { useProjectStore } from './projectStore';

let batches = 0;

/** Copies each design beside itself, as one history entry however many there are. */
export function duplicateLabels(nodeIds: readonly string[]): void {
  batches += 1;
  for (const nodeId of nodeIds) {
    useProjectStore.getState().duplicateLabel(nodeId, `duplicate-labels:${batches}`);
  }
}
