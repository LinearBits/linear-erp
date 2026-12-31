const OPEN_EVENT = 'linear-pad:open-search';

export function openGlobalSearch(): void;
export function openGlobalSearch(trigger: HTMLElement): void;
export function openGlobalSearch(trigger?: HTMLElement): void {
  if (typeof window === 'undefined') return;
  window.dispatchEvent(
    new CustomEvent(OPEN_EVENT, {
      detail: trigger instanceof HTMLElement ? trigger : null,
    }),
  );
}

export function subscribeGlobalSearch(onOpen: (trigger?: HTMLElement) => void): () => void {
  const handleOpen = (event: Event) => {
    onOpen(
      event instanceof CustomEvent && event.detail instanceof HTMLElement
        ? event.detail
        : undefined,
    );
  };
  window.addEventListener(OPEN_EVENT, handleOpen);
  return () => window.removeEventListener(OPEN_EVENT, handleOpen);
}
