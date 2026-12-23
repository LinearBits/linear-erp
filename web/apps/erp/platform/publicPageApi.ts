import { saveBlob } from '@erp-platform/api/attachments';
import { sendJson, unwrapData } from '@erp-platform/api/http';

export interface PublicFile {
  readonly file_name: string;
  readonly content_type: string;
  /** Base64. */
  readonly content: string;
}

/**
 * One call of a page that needs no account, below `/api/v1/public`. A secret
 * token goes in the body, never in the path: addresses are logged.
 */
export async function callPublicPage<T>(
  path: string,
  init: { readonly body?: unknown; readonly signal?: AbortSignal | undefined } = {},
): Promise<T> {
  const { data } = await sendJson<unknown>(`/api/v1/public/${path}`, {
    ...(init.body === undefined ? {} : { method: 'POST', body: init.body }),
    signal: init.signal,
  });
  return unwrapData<T>(data);
}

export function savePublicFile(file: PublicFile): void {
  const bytes = Uint8Array.from(atob(file.content), (char) => char.charCodeAt(0));
  saveBlob(new Blob([bytes], { type: file.content_type }), file.file_name);
}
