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

const TOAST_STORAGE_KEY = 'erp:pt-toast:v1';
const TOAST_EVENT = 'erp:pt-toast-change';

function readStoredToast(): StudioToast | null {
  try {
    if (typeof sessionStorage === 'undefined') return null;
    const raw = sessionStorage.getItem(TOAST_STORAGE_KEY);
    return raw ? (JSON.parse(raw) as StudioToast) : null;
  } catch {
    return null;
  }
}

function writeStoredToast(next: StudioToast | null): void {
  try {
    if (typeof sessionStorage === 'undefined') return;
    if (next === null) sessionStorage.removeItem(TOAST_STORAGE_KEY);
    else sessionStorage.setItem(TOAST_STORAGE_KEY, JSON.stringify(next));
  } catch {
    // Storage unavailable; still broadcast in-tab.
  }
}

function emit(next: StudioToast | null): void {
  if (typeof window === 'undefined') return;
  window.dispatchEvent(new CustomEvent<StudioToast | null>(TOAST_EVENT, { detail: next }));
}

export function subscribeStudioToast(listener: () => void): () => void {
  if (typeof window === 'undefined') return () => undefined;
  const onEvent = () => listener();
  window.addEventListener(TOAST_EVENT, onEvent);
  return () => {
    window.removeEventListener(TOAST_EVENT, onEvent);
  };
}

export function getStudioToast(): StudioToast | null {
  return readStoredToast();
}

export function showStudioToast(tone: StudioToastTone, message: string): number {
  const id = Date.now() * 1000 + Math.floor(Math.random() * 1000);
  const next: StudioToast = { id, tone, message };
  writeStoredToast(next);
  emit(next);
  return id;
}

/** Closes the toast; with an id, only if that toast is still the one showing. */
export function dismissStudioToast(id?: number): void {
  const current = readStoredToast();
  if (current === null || (id !== undefined && current.id !== id)) return;
  writeStoredToast(null);
  emit(null);
}
