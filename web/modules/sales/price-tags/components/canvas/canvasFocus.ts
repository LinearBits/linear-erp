export interface CanvasFocusRequest {
  nodeId: string;
  /** Element whose canvas hit box takes keyboard focus once the design is in view. */
  elementId?: string | undefined;
}

type Listener = (request: CanvasFocusRequest) => void;

const FOCUS_EVENT = 'erp:pt-canvas-focus';
const PENDING_FOCUS_KEY = 'erp:pt-pending-canvas-focus';
const COMMAND_EVENT = 'erp:pt-canvas-command';
const PENDING_COMMAND_KEY = 'erp:pt-pending-canvas-command';

function readPending<T>(key: string): T | null {
  try {
    if (typeof sessionStorage === 'undefined') return null;
    const raw = sessionStorage.getItem(key);
    if (!raw) return null;
    sessionStorage.removeItem(key);
    return JSON.parse(raw) as T;
  } catch {
    return null;
  }
}

function writePending(key: string, value: unknown): void {
  try {
    if (typeof sessionStorage === 'undefined') return;
    if (value === null) sessionStorage.removeItem(key);
    else sessionStorage.setItem(key, JSON.stringify(value));
  } catch {
    // Storage unavailable.
  }
}

/**
 * Asks the design canvas to bring a design into view. A request made while no
 * canvas is mounted (the print sheet is showing) waits for the next one.
 */
export function requestCanvasFocus(request: CanvasFocusRequest): void {
  if (typeof window === 'undefined') return;
  const event = new CustomEvent<CanvasFocusRequest>(FOCUS_EVENT, {
    cancelable: true,
    detail: request,
  });
  const handled = !window.dispatchEvent(event);
  writePending(PENDING_FOCUS_KEY, handled ? null : request);
}

export function subscribeCanvasFocus(listener: Listener): () => void {
  if (typeof window === 'undefined') return () => undefined;
  const onEvent = (event: Event) => {
    event.preventDefault();
    listener((event as CustomEvent<CanvasFocusRequest>).detail);
  };
  window.addEventListener(FOCUS_EVENT, onEvent);
  const pending = readPending<CanvasFocusRequest>(PENDING_FOCUS_KEY);
  if (pending) listener(pending);
  return () => {
    window.removeEventListener(FOCUS_EVENT, onEvent);
  };
}

/** View commands Quick actions sends the design canvas. */
export type CanvasCommand = 'fit-all' | 'zoom-selected' | 'zoom-100';

type CommandListener = (command: CanvasCommand) => void;

/**
 * Asks the design canvas to change its view. Like a focus request, one made
 * while the print sheet is showing waits for the canvas to mount.
 */
export function requestCanvasCommand(command: CanvasCommand): void {
  if (typeof window === 'undefined') return;
  const event = new CustomEvent<CanvasCommand>(COMMAND_EVENT, {
    cancelable: true,
    detail: command,
  });
  const handled = !window.dispatchEvent(event);
  writePending(PENDING_COMMAND_KEY, handled ? null : command);
}

export function subscribeCanvasCommand(listener: CommandListener): () => void {
  if (typeof window === 'undefined') return () => undefined;
  const onEvent = (event: Event) => {
    event.preventDefault();
    listener((event as CustomEvent<CanvasCommand>).detail);
  };
  window.addEventListener(COMMAND_EVENT, onEvent);
  const pending = readPending<CanvasCommand>(PENDING_COMMAND_KEY);
  if (pending) listener(pending);
  return () => {
    window.removeEventListener(COMMAND_EVENT, onEvent);
  };
}

export function focusElementHit(elementId: string): void {
  if (typeof document === 'undefined') return;
  const id = typeof CSS !== 'undefined' && CSS.escape ? CSS.escape(elementId) : elementId;
  document
    .querySelector<HTMLElement>(`.element-layer__hit[data-element-id="${id}"]`)
    ?.focus({ preventScroll: true });
}
