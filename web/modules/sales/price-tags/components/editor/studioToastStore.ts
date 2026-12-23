import { createRuntimeToken } from '@/lib/runtime/appRuntimeTypes';
import { currentAppRuntime } from '@/lib/runtime/currentAppRuntime';

export type StudioToastTone = 'working' | 'success' | 'error';

export interface StudioToast {
  id: number;
  tone: StudioToastTone;
  message: string;
}

/** How long each tone stays up; a working toast waits for its outcome. */
export const STUDIO_TOAST_MS: Record<StudioToastTone, number | null> = {
  working: null,
  success: 2800,
  error: 7000,
};

interface StudioToastState {
  current: StudioToast | null;
  sequence: number;
  readonly listeners: Set<() => void>;
}

const STUDIO_TOAST_TOKEN = createRuntimeToken<StudioToastState>('erp:price-tags:studio-toast');

function toastState(): StudioToastState {
  return currentAppRuntime().get(STUDIO_TOAST_TOKEN, () => ({
    current: null,
    sequence: 0,
    listeners: new Set(),
  }));
}

function show(state: StudioToastState, next: StudioToast | null): void {
  state.current = next;
  for (const listener of [...state.listeners]) listener();
}

export function subscribeStudioToast(listener: () => void): () => void {
  const { listeners } = toastState();
  listeners.add(listener);
  return () => void listeners.delete(listener);
}

export function getStudioToast(): StudioToast | null {
  return toastState().current;
}

export function showStudioToast(tone: StudioToastTone, message: string): number {
  const state = toastState();
  state.sequence += 1;
  show(state, { id: state.sequence, tone, message });
  return state.sequence;
}

/** Closes the toast; with an id, only if that toast is still the one showing. */
export function dismissStudioToast(id?: number): void {
  const state = toastState();
  if (state.current === null || (id !== undefined && state.current.id !== id)) return;
  show(state, null);
}
