/**
 * Wildcard subdomain utilities for Linear ERP workspaces (`<slug>.<baseDomain>`
 * and `<slug>.localhost` in local development).
 */

const RESERVED_SUBDOMAINS = new Set([
  'www',
  'app',
  'api',
  'admin',
  'platform',
  'mail',
  'docs',
  'status',
  'cdn',
  'static',
  'assets',
  'auth',
  'login',
  'signup',
  'erp',
  'pos',
  'learn',
  'jobs',
]);

function isIPAddress(hostname: string): boolean {
  return (
    /^\d{1,3}(\.\d{1,3}){3}$/.test(hostname) ||
    hostname.includes(':') ||
    hostname.startsWith('[')
  );
}

/**
 * Extracts the workspace subdomain slug from a browser hostname (for example
 * `shop-alpha.linearbits.com` -> `shop-alpha`, `shop-alpha.localhost` ->
 * `shop-alpha`). Returns `null` on apex domains, `localhost`, IP addresses, or
 * reserved platform subdomains.
 */
export function extractWorkspaceSubdomain(
  hostname: string = typeof window !== 'undefined' ? window.location.hostname : '',
  baseDomain?: string | undefined,
): string | null {
  const host = hostname.trim().toLowerCase().replace(/\.$/, '');
  if (!host || host === 'localhost' || isIPAddress(host)) return null;

  const cleanBase = baseDomain?.trim().toLowerCase().replace(/\.$/, '');
  if (cleanBase && cleanBase !== 'localhost') {
    if (host === cleanBase) return null;
    if (host.endsWith(`.${cleanBase}`)) {
      const sub = host.slice(0, -(cleanBase.length + 1));
      if (!sub || sub.includes('.') || RESERVED_SUBDOMAINS.has(sub)) return null;
      return sub;
    }
  }

  if (host.endsWith('.localhost')) {
    const sub = host.slice(0, -'.localhost'.length);
    if (!sub || sub.includes('.') || RESERVED_SUBDOMAINS.has(sub)) return null;
    return sub;
  }

  const parts = host.split('.');
  if (parts.length >= 3) {
    const sub = parts[0] ?? '';
    if (!sub || RESERVED_SUBDOMAINS.has(sub)) return null;
    return sub;
  }
  return null;
}

/**
 * Builds the live workspace URL for a chosen subdomain slug, preserving the
 * current protocol and port in local dev (`http://<slug>.localhost:5173/erp`)
 * and using `https://<slug>.<baseDomain><path>` in hosted environments.
 */
export function buildWorkspaceSubdomainUrl(
  slug: string,
  path = '/erp',
  options?: {
    readonly baseDomain?: string | undefined;
    readonly origin?: string | undefined;
  },
): string | null {
  const clean = slug.trim().toLowerCase();
  if (!clean || !/^[a-z0-9][a-z0-9-]{1,61}[a-z0-9]$/.test(clean)) return null;

  const cleanBase = options?.baseDomain?.trim().toLowerCase();
  const normalizedPath = path.startsWith('/') ? path : `/${path}`;

  if (cleanBase && cleanBase !== 'localhost' && !isIPAddress(cleanBase)) {
    return `https://${clean}.${cleanBase}${normalizedPath}`;
  }

  const rawOrigin =
    options?.origin ?? (typeof window !== 'undefined' ? window.location.origin : '');
  if (!rawOrigin) return null;
  try {
    const url = new URL(rawOrigin);
    const host = url.hostname.toLowerCase();
    const port = url.port ? `:${url.port}` : '';
    if (host === 'localhost' || host.endsWith('.localhost')) {
      return `${url.protocol}//${clean}.localhost${port}${normalizedPath}`;
    }
    if (isIPAddress(host)) return null;
    const parts = host.split('.');
    const apex = parts.length >= 3 ? parts.slice(1).join('.') : host;
    return `${url.protocol}//${clean}.${apex}${port}${normalizedPath}`;
  } catch {
    return null;
  }
}
