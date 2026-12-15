export interface CanvasFocusRequest {
  nodeId: string;
  /** Element whose canvas hit box takes keyboard focus once the design is in view. */
  elementId?: string | undefined;
}

type Listener = (request: CanvasFocusRequest) => void;

const listeners = new Set<Listener>();
let pending: CanvasFocusRequest | null = null;

/**
 * Asks the design canvas to bring a design into view. A request made while no
 * canvas is mounted (the print sheet is showing) waits for the next one.
 */
export function requestCanvasFocus(request: CanvasFocusRequest): void {
  if (listeners.size === 0) {
    pending = request;
    return;
  }
  pending = null;
  for (const listener of listeners) listener(request);
}

export function subscribeCanvasFocus(listener: Listener): () => void {
  listeners.add(listener);
  if (pending) {
    const request = pending;
    pending = null;
    listener(request);
  }
  return () => {
    listeners.delete(listener);
  };
}

/** View commands Quick actions sends the design canvas. */
export type CanvasCommand = 'fit-all' | 'zoom-selected' | 'zoom-100';

type CommandListener = (command: CanvasCommand) => void;

const commandListeners = new Set<CommandListener>();
let pendingCommand: CanvasCommand | null = null;

/**
 * Asks the design canvas to change its view. Like a focus request, one made
 * while the print sheet is showing waits for the canvas to mount.
 */
export function requestCanvasCommand(command: CanvasCommand): void {
  if (commandListeners.size === 0) {
    pendingCommand = command;
    return;
  }
  pendingCommand = null;
  for (const listener of commandListeners) listener(command);
}

export function subscribeCanvasCommand(listener: CommandListener): () => void {
  commandListeners.add(listener);
  if (pendingCommand) {
    const command = pendingCommand;
    pendingCommand = null;
    listener(command);
  }
  return () => {
    commandListeners.delete(listener);
  };
}

export function focusElementHit(elementId: string): void {
  if (typeof document === 'undefined') return;
  const id = typeof CSS !== 'undefined' && CSS.escape ? CSS.escape(elementId) : elementId;
  document
    .querySelector<HTMLElement>(`.element-layer__hit[data-element-id="${id}"]`)
    ?.focus({ preventScroll: true });
}
