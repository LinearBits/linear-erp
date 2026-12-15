import { CHUNK_LOAD_MESSAGE, isChunkLoadError } from '../../lib/chunkLoad';
import { showStudioToast } from '../editor/studioToastStore';

/**
 * The last line of defence: an error nobody caught, and a promise nobody
 * handled. Neither can be fixed from here, so the job is to say something
 * true in one toast instead of leaving the person staring at a half-drawn
 * screen — and to say it once, however many times the same fault repeats.
 *
 * Nothing leaves the browser: no telemetry, no network, no storage of the
 * message. The only thing recorded anywhere is the one-shot reload flag
 * below, which keeps a replaced deploy from reloading in a loop.
 */

/** How long the same message stays suppressed after it has been shown. */
export const ERROR_REPEAT_MS = 10_000;

export const UNEXPECTED_ERROR_MESSAGE =
  'Something went wrong in the background. Your project is still here — if the studio starts behaving oddly, reload the page.';

/** sessionStorage remembers the reload across it, which is the point. */
export const CHUNK_RELOAD_KEY = 'lb.erp.price-tags.chunk-reload';

/** The plain-English line for an error, or null when it isn't worth saying. */
export function errorToastMessage(error: unknown): string | null {
  if (isChunkLoadError(error)) return CHUNK_LOAD_MESSAGE;
  const message = error instanceof Error ? error.message : typeof error === 'string' ? error : '';
  const trimmed = message.trim();
  if (trimmed === '') return UNEXPECTED_ERROR_MESSAGE;
  // Browsers report a cross-origin script failure as this and nothing else.
  if (/^script error\.?$/i.test(trimmed)) return UNEXPECTED_ERROR_MESSAGE;
  return trimmed.length > 160 ? UNEXPECTED_ERROR_MESSAGE : trimmed;
}

interface Reporter {
  (message: string): void;
}

/**
 * Collapses a burst of identical faults into one toast. A different message
 * always gets through; the same one waits out `ERROR_REPEAT_MS`.
 */
export function createErrorReporter(
  show: Reporter,
  now: () => number = () => Date.now(),
  repeatMs: number = ERROR_REPEAT_MS,
): (error: unknown) => boolean {
  let lastMessage: string | null = null;
  let lastAt = -Infinity;
  return (error: unknown): boolean => {
    const message = errorToastMessage(error);
    if (message === null) return false;
    const at = now();
    if (message === lastMessage && at - lastAt < repeatMs) return false;
    lastMessage = message;
    lastAt = at;
    show(message);
    return true;
  };
}

interface SessionLike {
  getItem(key: string): string | null;
  setItem(key: string, value: string): void;
  removeItem(key: string): void;
}

function sessionStore(): SessionLike | null {
  try {
    const store = window.sessionStorage;
    // Safari's private mode hands back a store that throws on write.
    const probe = `${CHUNK_RELOAD_KEY}:probe`;
    store.setItem(probe, '1');
    store.removeItem(probe);
    return store;
  } catch {
    return null;
  }
}

/**
 * A deploy that replaced the one this tab loaded takes its build files with
 * it, so the next dynamic import 404s. One reload picks the new build up.
 * Without a session store to remember that reload a second failure would
 * reload again, and again — so with no store, nothing reloads.
 */
export function shouldReloadForStaleChunk(
  error: unknown,
  store: SessionLike | null = sessionStore(),
): boolean {
  if (!isChunkLoadError(error)) return false;
  if (!store) return false;
  try {
    if (store.getItem(CHUNK_RELOAD_KEY) === '1') return false;
    store.setItem(CHUNK_RELOAD_KEY, '1');
    return true;
  } catch {
    return false;
  }
}

/**
 * Installs the window-level handlers. Returns the uninstaller, so a test —
 * or a hot reload — can take them off again.
 */
export function installGlobalErrorHandlers(
  options: {
    show?: Reporter | undefined;
    reload?: (() => void) | undefined;
    session?: SessionLike | null | undefined;
  } = {},
): () => void {
  const show = options.show ?? ((message: string) => showStudioToast('error', message));
  const reload = options.reload ?? (() => window.location.reload());
  const session = 'session' in options ? options.session : sessionStore();
  const report = createErrorReporter(show);

  const handle = (error: unknown): void => {
    if (shouldReloadForStaleChunk(error, session ?? null)) {
      reload();
      return;
    }
    report(error);
  };

  const onError = (event: ErrorEvent): void => {
    handle(event.error ?? event.message);
  };
  const onRejection = (event: PromiseRejectionEvent): void => {
    handle(event.reason);
  };

  window.addEventListener('error', onError);
  window.addEventListener('unhandledrejection', onRejection);
  return () => {
    window.removeEventListener('error', onError);
    window.removeEventListener('unhandledrejection', onRejection);
  };
}
