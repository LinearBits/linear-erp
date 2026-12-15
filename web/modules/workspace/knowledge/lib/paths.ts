import { erpModulePath } from '@erp/erpPaths';

/** The editor on a new article, or on `id` (with its version history open when asked). */
export function editorPath(id?: string, history = false): string {
  const base = erpModulePath('knowledge', 'write');
  return id ? `${base}?id=${encodeURIComponent(id)}${history ? '&history=1' : ''}` : base;
}

/** The review and publishing list, opened on `id` when given. */
export function articlesPath(id?: string): string {
  const base = erpModulePath('knowledge', 'articles');
  return id ? `${base}?record=${encodeURIComponent(id)}` : base;
}
