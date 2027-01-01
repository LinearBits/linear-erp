/** True in real browsers with Canvas 2D; false in SSR and happy-dom/jsdom test runners. */
export function canUseCanvas2d(): boolean {
  if (typeof document === 'undefined' || typeof window === 'undefined') return false;
  if (typeof navigator !== 'undefined' && /jsdom|happy-dom/i.test(navigator.userAgent))
    return false;
  try {
    const canvas = document.createElement('canvas');
    return typeof canvas.getContext === 'function' && canvas.getContext('2d') !== null;
  } catch {
    return false;
  }
}

/** Resolves CSS token expressions like `var(--good, #16a34a)` against a mounted element. */
export function resolveCssColor(token: string, element: HTMLElement | null): string {
  const trimmed = token.trim();
  if (
    (!trimmed.startsWith('var(') && !trimmed.startsWith('color-mix(')) ||
    !element ||
    typeof getComputedStyle !== 'function'
  ) {
    return trimmed;
  }
  const probe = document.createElement('span');
  probe.style.color = trimmed;
  probe.style.display = 'none';
  element.appendChild(probe);
  const resolved = getComputedStyle(probe).color || '#2563eb';
  probe.remove();
  return resolved;
}
