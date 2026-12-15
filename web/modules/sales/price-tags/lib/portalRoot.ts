import { hueForCategory } from '@linearbits/sdk';

let host: HTMLElement | null = null;

/**
 * Where the studio's floating layers (tooltips, context menus) portal: a body
 * child carrying the studio's scope class and the Sales hue, so they keep the
 * studio's styles outside the page frame.
 */
export function studioPortalRoot(): HTMLElement {
  if (host?.isConnected) return host;
  host = document.createElement('div');
  host.className = 'erp-price-tags pt-portal';
  host.dataset.erpHue = hueForCategory('Sales');
  document.body.appendChild(host);
  return host;
}
