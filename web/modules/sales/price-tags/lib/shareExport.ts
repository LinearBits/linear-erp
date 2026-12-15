export const CLIPBOARD_IMAGE_MIME = 'image/png';

type ClipboardItemValue = Blob | Promise<Blob>;

interface ClipboardItemCtor {
  new (items: Record<string, ClipboardItemValue>): unknown;
  supports?: ((type: string) => boolean) | undefined;
}

/** The slice of the browser the copy and share actions depend on, injectable for tests. */
export interface ShareEnvironment {
  navigator?:
    | {
        clipboard?: { write?: unknown } | null | undefined;
        share?: unknown;
        canShare?: unknown;
      }
    | null
    | undefined;
  ClipboardItem?: unknown;
  isSecureContext?: boolean | undefined;
}

export function browserShareEnvironment(): ShareEnvironment {
  const scope = globalThis as typeof globalThis & {
    ClipboardItem?: unknown;
    isSecureContext?: boolean | undefined;
  };
  return {
    navigator: typeof navigator === 'undefined' ? null : navigator,
    ClipboardItem: scope.ClipboardItem,
    isSecureContext: scope.isSecureContext,
  };
}

function errorName(error: unknown): string {
  return typeof error === 'object' && error !== null && 'name' in error
    ? String((error as { name: unknown }).name)
    : '';
}

export function isAbortError(error: unknown): boolean {
  return errorName(error) === 'AbortError';
}

/** True where a PNG can be written to the clipboard: ClipboardItem, clipboard.write and a secure page. */
export function canCopyImage(env: ShareEnvironment = browserShareEnvironment()): boolean {
  if (env.isSecureContext === false) return false;
  if (typeof env.ClipboardItem !== 'function') return false;
  if (typeof env.navigator?.clipboard?.write !== 'function') return false;
  const supports = (env.ClipboardItem as ClipboardItemCtor).supports;
  if (typeof supports !== 'function') return true;
  try {
    return supports.call(env.ClipboardItem, CLIPBOARD_IMAGE_MIME) === true;
  } catch {
    return false;
  }
}

export type CopyFailure = 'blocked' | 'insecure' | 'unsupported' | 'render';

export type CopyOutcome =
  | { status: 'copied' }
  | { status: 'unsupported'; message: string }
  | { status: 'failed'; reason: CopyFailure | 'unknown'; message: string };

const COPY_UNSUPPORTED = 'This browser can’t copy images to the clipboard.';

export function describeCopyError(error: unknown): {
  reason: CopyFailure | 'unknown';
  message: string;
} {
  switch (errorName(error)) {
    case 'NotAllowedError':
      return {
        reason: 'blocked',
        message:
          'The browser didn’t allow copying. Click the page and try again, or allow clipboard access for this site.',
      };
    case 'SecurityError':
      return {
        reason: 'insecure',
        message: 'Copying images needs a secure (https) page.',
      };
    case 'NotSupportedError':
    case 'DataError':
      return { reason: 'unsupported', message: COPY_UNSUPPORTED };
    default:
      return {
        reason: 'unknown',
        message: 'The image couldn’t be copied. Try again.',
      };
  }
}

/**
 * Writes a PNG to the clipboard. The clipboard write starts before the image is
 * ready (the blob may be a promise), so the click that asked for it still
 * counts as the user gesture in Safari while a large render finishes.
 */
export function copyImageBlob(
  image: Blob | Promise<Blob>,
  env: ShareEnvironment = browserShareEnvironment(),
): Promise<CopyOutcome> {
  if (!canCopyImage(env))
    return Promise.resolve({
      status: 'unsupported',
      message: COPY_UNSUPPORTED,
    });

  let renderError: unknown = null;
  const png = Promise.resolve(image)
    .then((blob) => {
      if (blob.type !== '' && blob.type !== CLIPBOARD_IMAGE_MIME)
        throw new Error('Only PNG images can be copied.');
      return blob;
    })
    .catch((error: unknown) => {
      renderError = error ?? new Error('The design couldn’t be rendered.');
      throw renderError;
    });
  png.catch(() => undefined);

  const Item = env.ClipboardItem as ClipboardItemCtor;
  const write = env.navigator!.clipboard!.write as (items: unknown[]) => Promise<void>;
  const clipboard = env.navigator!.clipboard;

  const attempt = async (): Promise<void> => {
    let item: unknown;
    try {
      item = new Item({ [CLIPBOARD_IMAGE_MIME]: png });
    } catch {
      item = new Item({ [CLIPBOARD_IMAGE_MIME]: await png });
    }
    await write.call(clipboard, [item]);
  };

  return attempt().then(
    (): CopyOutcome => ({ status: 'copied' }),
    (error: unknown): CopyOutcome => {
      if (renderError !== null)
        return {
          status: 'failed',
          reason: 'render',
          message:
            renderError instanceof Error && renderError.message
              ? renderError.message
              : 'The design couldn’t be rendered as an image.',
        };
      const { reason, message } = describeCopyError(error);
      return { status: 'failed', reason, message };
    },
  );
}

export function fileFromBlob(
  blob: Blob,
  fileName: string,
  lastModified: number = Date.now(),
): File | null {
  if (typeof File !== 'function') return null;
  try {
    return new File([blob], fileName, { type: blob.type, lastModified });
  } catch {
    return null;
  }
}

/** navigator.canShare({ files }) guarded for browsers without the Web Share API. */
export function canShareFiles(
  files: readonly File[],
  env: ShareEnvironment = browserShareEnvironment(),
): boolean {
  const nav = env.navigator;
  if (files.length === 0 || !nav) return false;
  if (typeof nav.share !== 'function' || typeof nav.canShare !== 'function') return false;
  try {
    return (
      (nav.canShare as (data: ShareData) => boolean).call(nav, {
        files: [...files],
      }) === true
    );
  } catch {
    return false;
  }
}

export type ShareOutcome =
  | { status: 'shared' }
  | { status: 'cancelled' }
  | { status: 'unsupported' }
  | { status: 'failed'; message: string };

export function describeShareError(error: unknown): string {
  switch (errorName(error)) {
    case 'NotAllowedError':
      return 'The browser didn’t allow sharing. Press Share… again.';
    case 'DataError':
    case 'TypeError':
    case 'NotSupportedError':
      return 'This file can’t be shared from this browser.';
    default:
      return 'Sharing didn’t work.';
  }
}

/**
 * Opens the system share sheet. navigator.share is called before anything is
 * awaited, so it runs inside the click that asked for it; a dismissed sheet
 * resolves as "cancelled" rather than an error.
 */
export function shareFiles(
  files: readonly File[],
  details: { title?: string | undefined; text?: string | undefined },
  env: ShareEnvironment = browserShareEnvironment(),
): Promise<ShareOutcome> {
  if (!canShareFiles(files, env)) return Promise.resolve({ status: 'unsupported' });
  const nav = env.navigator!;
  const data: ShareData = { files: [...files] };
  if (details.title) data.title = details.title;
  if (details.text) data.text = details.text;
  let pending: Promise<void>;
  try {
    pending = Promise.resolve((nav.share as (data: ShareData) => Promise<void>).call(nav, data));
  } catch (error) {
    pending = Promise.reject(error);
  }
  return pending.then(
    (): ShareOutcome => ({ status: 'shared' }),
    (error: unknown): ShareOutcome =>
      isAbortError(error)
        ? { status: 'cancelled' }
        : { status: 'failed', message: describeShareError(error) },
  );
}
