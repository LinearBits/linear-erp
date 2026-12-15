import { docsPaths } from './paths';

export type LinkTarget =
  | { readonly kind: 'route'; readonly to: string }
  | { readonly kind: 'anchor'; readonly id: string }
  | { readonly kind: 'external'; readonly href: string }
  | { readonly kind: 'none' };

/** The doc a link sits in; relative links resolve against its folder. */
export type LinkSource = { readonly kind: 'doc'; readonly id: string };

function splitHash(href: string): { path: string; hash: string | undefined } {
  const at = href.indexOf('#');
  return at === -1
    ? { path: href, hash: undefined }
    : { path: href.slice(0, at), hash: href.slice(at + 1) || undefined };
}

function safeDecode(text: string): string {
  try {
    return decodeURIComponent(text);
  } catch {
    return text;
  }
}

function docIdOf(path: string): string {
  return path
    .replace(/\.mdx?$/i, '')
    .replace(/\/index$/i, '')
    .replace(/\/+$/, '');
}

function normalize(parts: readonly string[]): string[] | null {
  const out: string[] = [];
  for (const part of parts) {
    if (!part || part === '.') continue;
    if (part === '..') {
      if (!out.length) return null;
      out.pop();
    } else out.push(part);
  }
  return out;
}

/**
 * Maps a Markdown link to the ERP: Docusaurus `/docs/…` URLs and relative
 * `.md` links become reader routes, http(s)/mailto stay external, and old
 * `/blog` URLs or any other scheme (`javascript:` …) are dropped.
 */
export function resolveContentHref(href: string, source: LinkSource): LinkTarget {
  const raw = href.trim();
  if (!raw) return { kind: 'none' };
  if (raw.startsWith('#'))
    return raw.length > 1 ? { kind: 'anchor', id: safeDecode(raw.slice(1)) } : { kind: 'none' };
  if (/^(?:https?:|mailto:)/i.test(raw)) return { kind: 'external', href: raw };
  if (/^[a-z][a-z0-9+.-]*:/i.test(raw) || raw.startsWith('//')) return { kind: 'none' };

  const { path, hash } = splitHash(raw);
  if (path.startsWith('/')) {
    const docs = /^\/docs\/(.+)$/.exec(path);
    if (docs?.[1]) return { kind: 'route', to: docsPaths.doc(docIdOf(docs[1]), hash) };
    if (path === '/docs' || path === '/docs/') return { kind: 'route', to: docsPaths.home };
    if (path === '/blog' || path.startsWith('/blog/')) return { kind: 'none' };
    return { kind: 'external', href: raw };
  }

  const folder = source.id.split('/').slice(0, -1);
  const parts = normalize([...folder, ...path.split('/')]);
  if (!parts?.length) return { kind: 'none' };
  return { kind: 'route', to: docsPaths.doc(docIdOf(parts.join('/')), hash) };
}

/** Image sources the reader may load: https, or files this module ships in `/erp-apps/docs/`. */
export function resolveImageSrc(src: string): string | undefined {
  const raw = src.trim();
  if (/^https:\/\//i.test(raw)) return raw;
  if (raw.startsWith('/erp-apps/docs/') && !raw.includes('..')) return raw;
  return undefined;
}
