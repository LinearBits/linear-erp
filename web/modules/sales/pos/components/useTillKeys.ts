import { useEffect } from 'react';
import { isBehindModal, isTypingTarget } from '@erp/components/pageKeys';

/**
 * Keyboard cockpit bindings while a till is active and uncovered:
 * ⌘K/Ctrl+K command palette, ? hotkey HUD, F2 Customer 360, F3 Price Check,
 * F4 Park, F5 Cart Discount, F6 Return, F7 Cash Out / Safe Drop,
 * F8 Last Receipt, F9 Pay, F10 Cash Drawer, F12 Shift X-Report.
 */
export function useTillKeys(
  enabled: boolean,
  keys: {
    readonly onPay: () => void;
    readonly onPark: () => void;
    readonly onCommandPalette?: (() => void) | undefined;
    readonly onShortcuts?: (() => void) | undefined;
    readonly onCustomer360?: (() => void) | undefined;
    readonly onPriceCheck?: (() => void) | undefined;
    readonly onDiscount?: (() => void) | undefined;
    readonly onReturn?: (() => void) | undefined;
    readonly onCashOut?: (() => void) | undefined;
    readonly onLastReceipt?: (() => void) | undefined;
    readonly onOpenDrawer?: (() => void) | undefined;
    readonly onShiftReport?: (() => void) | undefined;
  },
): void {
  useEffect(() => {
    if (!enabled) return undefined;
    const onKey = (event: KeyboardEvent) => {
      if (isBehindModal()) return;
      if ((event.metaKey || event.ctrlKey) && !event.altKey && event.key.toLowerCase() === 'k') {
        if (!keys.onCommandPalette) return;
        event.preventDefault();
        keys.onCommandPalette();
        return;
      }
      if (event.ctrlKey || event.metaKey || event.altKey) return;
      if (event.key === '?' && !isTypingTarget(event.target)) {
        if (!keys.onShortcuts) return;
        event.preventDefault();
        keys.onShortcuts();
        return;
      }
      switch (event.key) {
        case 'F2':
          if (keys.onCustomer360) {
            event.preventDefault();
            keys.onCustomer360();
          }
          break;
        case 'F3':
          if (keys.onPriceCheck) {
            event.preventDefault();
            keys.onPriceCheck();
          }
          break;
        case 'F4':
          event.preventDefault();
          keys.onPark();
          break;
        case 'F5':
          if (keys.onDiscount) {
            event.preventDefault();
            keys.onDiscount();
          }
          break;
        case 'F6':
          if (keys.onReturn) {
            event.preventDefault();
            keys.onReturn();
          }
          break;
        case 'F7':
          if (keys.onCashOut) {
            event.preventDefault();
            keys.onCashOut();
          }
          break;
        case 'F8':
          if (keys.onLastReceipt) {
            event.preventDefault();
            keys.onLastReceipt();
          }
          break;
        case 'F9':
          event.preventDefault();
          keys.onPay();
          break;
        case 'F10':
          if (keys.onOpenDrawer) {
            event.preventDefault();
            keys.onOpenDrawer();
          }
          break;
        case 'F12':
          if (keys.onShiftReport) {
            event.preventDefault();
            keys.onShiftReport();
          }
          break;
        default:
          break;
      }
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  });
}
