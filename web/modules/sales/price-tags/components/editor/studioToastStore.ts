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

let current: StudioToast | null = null;
let sequence = 0;
const listeners = new Set<() => void>();

function emit(): void {
  for (const listener of listeners) listener();
}

export function subscribeStudioToast(listener: () => void): () => void {
  listeners.add(listener);
  return () => {
    listeners.delete(listener);
  };
}

export function getStudioToast(): StudioToast | null {
  return current;
}

export function showStudioToast(tone: StudioToastTone, message: string): number {
  sequence += 1;
  current = { id: sequence, tone, message };
  emit();
  return sequence;
}

/** Closes the toast; with an id, only if that toast is still the one showing. */
export function dismissStudioToast(id?: number): void {
  if (current === null || (id !== undefined && current.id !== id)) return;
  current = null;
  emit();
}
