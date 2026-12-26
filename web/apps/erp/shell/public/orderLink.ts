/* The payment provider is not told a guest's order link, so it cannot send them
 * back to it: the tab keeps the link while its guest is away paying. */

const LINK_KEY = 'erp:order-paying';

export function keepOrderLink(token: string): void {
  try {
    if (token) window.sessionStorage.setItem(LINK_KEY, token);
    else window.sessionStorage.removeItem(LINK_KEY);
  } catch {
    // Storage is refused: the guest opens the order's link again after paying.
  }
}

export function keptOrderLink(): string {
  try {
    return window.sessionStorage.getItem(LINK_KEY) ?? '';
  } catch {
    return '';
  }
}
