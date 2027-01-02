import type { MouseEvent } from 'react';

export function isPlainLeftClick(event: MouseEvent<HTMLElement>): boolean {
  return !event.metaKey && !event.ctrlKey && !event.shiftKey && !event.altKey && event.button === 0;
}
