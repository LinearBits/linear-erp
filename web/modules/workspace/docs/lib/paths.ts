import { erpModulePath } from '@erp/erpPaths';

const DOCS_MODULE_ID = 'docs';

function withQuery(path: string, params: Readonly<Record<string, string | undefined>>): string {
  const query = new URLSearchParams();
  for (const [key, value] of Object.entries(params)) if (value) query.set(key, value);
  const text = query.toString();
  return text ? `${path}?${text}` : path;
}

/** In-ERP paths of the docs library's screens. */
export const docsPaths = {
  home: erpModulePath(DOCS_MODULE_ID),
  doc: (id: string, hash?: string) =>
    `${erpModulePath(DOCS_MODULE_ID, `read/${id}`)}${hash ? `#${hash}` : ''}`,
  search: (query?: string) => withQuery(erpModulePath(DOCS_MODULE_ID, 'search'), { q: query }),
} as const;
