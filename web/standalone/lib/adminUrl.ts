import { knownAppOrigins, publicAppUrl } from '@linearbits/shared/api/config';

export function getAdminUrl(path = '/admin'): string {
  const clean = path.startsWith('/') ? path : `/${path}`;
  return clean;
}

export function platformAdminUrl(path = '/admin'): string {
  const clean = path.startsWith('/') ? path : `/${path}`;
  if (typeof window !== 'undefined') {
    const origins = knownAppOrigins();
    const core = publicAppUrl().replace(/\/+$/, '');
    if (origins.includes(new URL(core).origin) && window.location.origin !== core) {
      return `${core}${clean}`;
    }
  }
  return clean;
}
