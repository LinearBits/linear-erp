import { createRuntimeToken } from '@/lib/runtime/appRuntimeTypes';
import { currentAppRuntime } from '@/lib/runtime/currentAppRuntime';

export interface CanvasFocusRequest {
  nodeId: string;
  /** Element whose canvas hit box takes keyboard focus once the design is in view. */
  elementId?: string | undefined;
}

/** View commands Quick actions sends the design canvas. */
export type CanvasCommand = 'fit-all' | 'zoom-selected' | 'zoom-100';

type Listener<T> = (message: T) => void;

/** Messages for the mounted canvas; the latest one waits when none is mounted. */
interface Mailbox<T> {
  readonly listeners: Set<Listener<T>>;
  pending: T | null;
}

const newMailbox = <T>(): Mailbox<T> => ({ listeners: new Set(), pending: null });

const FOCUS_TOKEN = createRuntimeToken<Mailbox<CanvasFocusRequest>>('erp:price-tags:canvas-focus');
const COMMAND_TOKEN = createRuntimeToken<Mailbox<CanvasCommand>>('erp:price-tags:canvas-command');

const focusBox = () => currentAppRuntime().get(FOCUS_TOKEN, () => newMailbox());
const commandBox = () => currentAppRuntime().get(COMMAND_TOKEN, () => newMailbox());

function send<T>(box: Mailbox<T>, message: T): void {
  box.pending = box.listeners.size === 0 ? message : null;
  for (const listener of [...box.listeners]) listener(message);
}

function receive<T>(box: Mailbox<T>, listener: Listener<T>): () => void {
  box.listeners.add(listener);
  const waiting = box.pending;
  box.pending = null;
  if (waiting !== null) listener(waiting);
  return () => void box.listeners.delete(listener);
}

/**
 * Asks the design canvas to bring a design into view. A request made while no
 * canvas is mounted (the print sheet is showing) waits for the next one.
 */
export function requestCanvasFocus(request: CanvasFocusRequest): void {
  send(focusBox(), request);
}

export function subscribeCanvasFocus(listener: Listener<CanvasFocusRequest>): () => void {
  return receive(focusBox(), listener);
}

/**
 * Asks the design canvas to change its view. Like a focus request, one made
 * while the print sheet is showing waits for the canvas to mount.
 */
export function requestCanvasCommand(command: CanvasCommand): void {
  send(commandBox(), command);
}

export function subscribeCanvasCommand(listener: Listener<CanvasCommand>): () => void {
  return receive(commandBox(), listener);
}

export function focusElementHit(elementId: string): void {
  if (typeof document === 'undefined') return;
  const id = typeof CSS !== 'undefined' && CSS.escape ? CSS.escape(elementId) : elementId;
  document
    .querySelector<HTMLElement>(`.element-layer__hit[data-element-id="${id}"]`)
    ?.focus({ preventScroll: true });
}
