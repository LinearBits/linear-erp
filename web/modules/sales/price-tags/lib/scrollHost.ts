/**
 * The element a studio page scrolls in: the studio root inside the ERP page
 * (`.pt-scroll > .pt-route`), or null where the document itself scrolls.
 */
export function scrollHostOf(element: Element | null): HTMLElement | null {
  return element?.closest<HTMLElement>('.pt-scroll > .pt-route') ?? null;
}

/** Scroll offset and top edge of a page's scroller, the window when none. */
export function scrollMetrics(host: HTMLElement | null): {
  scrollTop: number;
  top: number;
} {
  if (host) {
    return { scrollTop: host.scrollTop, top: host.getBoundingClientRect().top };
  }
  return { scrollTop: window.scrollY, top: 0 };
}
