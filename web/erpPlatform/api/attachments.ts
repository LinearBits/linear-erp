import { callErpFunction, erpRequest, sendErpFile } from './client';
import { invalidateErpResources } from './useErpResource';

/**
 * Files kept with a record. They have no public address: the server asks for
 * the right to the record on every call, so a file is fetched and then shown.
 */

export interface Attachment {
  readonly id: string;
  /** `issued` is the document as the server issued it; it is never removed. */
  readonly kind: 'file' | 'receipt' | 'issued';
  readonly file_name: string;
  readonly content_type: string;
  readonly size_bytes: number;
  readonly uploaded_by?: string | undefined;
  readonly created_at: string;
}

export interface RecordFiles {
  readonly items: readonly Attachment[];
  readonly can_add: boolean;
  readonly can_remove: boolean;
  readonly keep_reason?: string | undefined;
  readonly refused?: string | undefined;
  readonly max_bytes: number;
  readonly max_files: number;
}

/** The types the server takes, for a file picker. */
export const ATTACHMENT_ACCEPT =
  '.pdf,.jpg,.jpeg,.png,.gif,.webp,.docx,.xlsx,.csv,.txt,.mp3,.wav,.ogg';

export function attachmentsKey(entity: string, recordId: string): string {
  return `attachments:${entity}:${recordId}`;
}

export function listAttachments(
  entity: string,
  recordId: string,
  signal?: AbortSignal,
): Promise<RecordFiles> {
  return callErpFunction<RecordFiles>(
    'listAttachments',
    { entity_type: entity, entity_id: recordId },
    signal,
  );
}

/** An id for one upload: sending it again with the same id keeps one file. */
export function newUploadId(): string {
  return typeof crypto !== 'undefined' && 'randomUUID' in crypto
    ? crypto.randomUUID()
    : `upload-${Date.now()}-${Math.random().toString(36).slice(2)}`;
}

/** Keeps `file` with a record. */
export async function addAttachment(
  entity: string,
  recordId: string,
  file: File,
  options: {
    readonly kind?: 'file' | 'receipt' | undefined;
    readonly uploadId?: string | undefined;
    readonly signal?: AbortSignal | undefined;
  } = {},
): Promise<Attachment> {
  const kept = await sendErpFile<Attachment>(
    `/api/v1/attachments/${encodeURIComponent(entity)}/${encodeURIComponent(recordId)}/files`,
    file,
    file.name,
    {
      query: { kind: options.kind, upload_id: options.uploadId ?? newUploadId() },
      signal: options.signal,
    },
  );
  invalidateErpResources(attachmentsKey(entity, recordId));
  return kept;
}

export function removeAttachment(id: string, reason: string): Promise<unknown> {
  return callErpFunction('removeAttachment', { id, reason });
}

export function readAttachment(id: string, signal?: AbortSignal): Promise<Blob> {
  return erpRequest<Blob>(`/api/v1/attachments/${encodeURIComponent(id)}/file`, {
    blob: true,
    signal,
  });
}

/** Saves bytes to the person's computer under `fileName`. */
export function saveBlob(blob: Blob, fileName: string): void {
  const url = URL.createObjectURL(blob);
  const link = document.createElement('a');
  link.href = url;
  link.download = fileName;
  document.body.append(link);
  link.click();
  link.remove();
  // Safari reads the blob after the click returns: revoking at once cancels the download.
  window.setTimeout(() => URL.revokeObjectURL(url), 60_000);
}

/** Types a browser shows by itself and that cannot run script in the page's origin. */
function showsInTab(contentType: string): boolean {
  return contentType === 'application/pdf' || contentType.startsWith('image/');
}

/**
 * Shows a file in a new tab, or saves it when the browser cannot show it or
 * the tab was blocked. Call it from the click itself: the tab is opened before
 * the bytes arrive.
 */
export async function openAttachment(
  file: Pick<Attachment, 'id' | 'file_name' | 'content_type'>,
): Promise<void> {
  const tab = showsInTab(file.content_type) ? window.open('', '_blank') : null;
  try {
    const blob = await readAttachment(file.id);
    if (!tab) {
      saveBlob(blob, file.file_name);
      return;
    }
    const url = URL.createObjectURL(blob);
    tab.opener = null;
    tab.location.replace(url);
    window.setTimeout(() => URL.revokeObjectURL(url), 60_000);
  } catch (error) {
    tab?.close();
    throw error;
  }
}
