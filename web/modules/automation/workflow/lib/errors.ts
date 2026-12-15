/** A step whose settings cannot be saved; `nodeId` names it once known. */
export class WorkflowGraphError extends Error {
  readonly nodeId: string | undefined;

  constructor(message: string, nodeId?: string) {
    super(message);
    this.name = 'WorkflowGraphError';
    this.nodeId = nodeId;
  }

  forNode(nodeId: string): WorkflowGraphError {
    return new WorkflowGraphError(this.message, nodeId);
  }
}
