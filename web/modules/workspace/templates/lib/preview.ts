import { erpRequest, getEntity } from '@erp-platform/api/client';
import { unwrapData } from '@erp-platform/api/http';
import type { DocumentKind } from './catalog';
import { loadStandardLayout } from './requests';

export interface PreviewTarget {
  readonly kind: DocumentKind;
  /** A saved template; null for the standard layout or a starter. */
  readonly templateId: string | null;
  /** A starter that is not installed: its id and markup. */
  readonly starter?: { readonly id: string; readonly content: string } | undefined;
  readonly title: string;
}

export function previewKey(target: PreviewTarget): string {
  return `templates:preview:${target.kind}:${target.templateId ?? target.starter?.id ?? 'standard'}`;
}

async function templateMarkup(id: string, signal: AbortSignal): Promise<string> {
  const record = await getEntity('Template', id, signal);
  return typeof record['content'] === 'string' ? record['content'] : '';
}

/** The layout filled with the server's sample document (`POST /templates/preview`). */
export async function renderPreview(
  target: PreviewTarget,
  signal: AbortSignal,
): Promise<{ html: string; content: string }> {
  const content =
    target.starter?.content ??
    (target.templateId
      ? await templateMarkup(target.templateId, signal)
      : await loadStandardLayout(signal));
  const rendered = unwrapData<{ html?: unknown } | null>(
    await erpRequest('/api/v1/templates/preview', {
      method: 'POST',
      read: true,
      body: { category: target.kind, content },
      signal,
    }),
  );
  return { html: typeof rendered?.html === 'string' ? rendered.html : '', content };
}
