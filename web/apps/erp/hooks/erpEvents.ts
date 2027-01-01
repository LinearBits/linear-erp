/**
 * Lightweight browser event seam allowing components below the shell layer
 * (`ViewOptions`, `PlatformPaletteSync`, modules) to open shell-owned drawers
 * such as the My Role & Access inspector without violating the layer DAG.
 */

const ROLE_ACCESS_EVENT = 'lb:erp:open-role-access';
const SHORTCUTS_EVENT = 'lb:erp:open-shortcuts';

export function openErpRoleAccess(): void {
  if (typeof window === 'undefined') return;
  window.dispatchEvent(new CustomEvent(ROLE_ACCESS_EVENT));
}

export function subscribeErpRoleAccess(onOpen: () => void): () => void {
  if (typeof window === 'undefined') return () => undefined;
  const handler = () => onOpen();
  window.addEventListener(ROLE_ACCESS_EVENT, handler);
  return () => window.removeEventListener(ROLE_ACCESS_EVENT, handler);
}

export function openErpShortcuts(): void {
  if (typeof window === 'undefined') return;
  window.dispatchEvent(new CustomEvent(SHORTCUTS_EVENT));
}

export function subscribeErpShortcuts(onOpen: () => void): () => void {
  if (typeof window === 'undefined') return () => undefined;
  const handler = () => onOpen();
  window.addEventListener(SHORTCUTS_EVENT, handler);
  return () => window.removeEventListener(SHORTCUTS_EVENT, handler);
}
