import { erpModulePath } from '@erp/erpPaths';
import { erpRequest, getEntity } from '@erp-platform/api/client';
import { unwrapData } from '@erp-platform/api/http';
import { isDocumentKind, readPartials, type DocumentKind, type PartialRow } from './catalog';

/** The built-in layout's markup (`GET /templates/standard`). */
export async function loadStandardLayout(signal: AbortSignal): Promise<string> {
  const body = unwrapData<{ content?: unknown } | null>(
    await erpRequest('/api/v1/templates/standard', { signal }),
  );
  return typeof body?.content === 'string' ? body.content : '';
}

interface CopySource {
  readonly name: string;
  readonly category?: DocumentKind | undefined;
  readonly content: string;
}

/** What the designer's `?from=` names: `standard`, a starter's id, or a saved template's. */
export async function loadCopySource(from: string, signal: AbortSignal): Promise<CopySource> {
  if (from === 'standard') {
    return { name: 'Copy of the standard layout', content: await loadStandardLayout(signal) };
  }
  const { starterDocument } = await import('./starterDocumentTemplates');
  const starter = starterDocument(from);
  if (starter) {
    return {
      name: `${starter.name} (copy)`,
      category: starter.category,
      content: starter.content,
    };
  }
  const row = await getEntity('Template', from, signal);
  return {
    name: `${String(row['name'] ?? 'Template')} (copy)`,
    category: isDocumentKind(row['category']) ? row['category'] : undefined,
    content: String(row['content'] ?? ''),
  };
}

/** The company's partials (`GET /templates/partials`). */
export async function loadPartials(signal: AbortSignal): Promise<PartialRow[]> {
  return readPartials(unwrapData(await erpRequest('/api/v1/templates/partials', { signal })));
}

export function errorText(err: unknown, fallback: string): string {
  return err instanceof Error && err.message ? err.message : fallback;
}

/** A template's record sheet. */
export function templateRecordPath(id: string): string {
  return `${erpModulePath('templates', 'documents')}?record=${encodeURIComponent(id)}`;
}

/** The designer on a saved template, or on a copy of the standard layout. */
export function designerPath(kind: DocumentKind, templateId: string | null): string {
  return `${erpModulePath('templates', 'designer')}?kind=${kind}${
    templateId ? `&template=${encodeURIComponent(templateId)}` : '&from=standard'
  }`;
}

/** The designer on an unsaved copy of a saved template or of a starter. */
export function customizePath(kind: DocumentKind, sourceId: string): string {
  return `${erpModulePath('templates', 'designer')}?kind=${kind}&from=${encodeURIComponent(sourceId)}`;
}

/** The designer's anchor for its new-partial form. */
export const PARTIALS_ANCHOR = 'your-partials';

/** The designer, opened and scrolled to its new-partial form. */
export function newPartialPath(): string {
  return `${erpModulePath('templates', 'designer')}#${PARTIALS_ANCHOR}`;
}
