import { cn, focusRing } from '@linearbits/sdk/ui';

/** A flush list of rows inside an unpadded section body. */
export const ROW_LIST =
  'm-0 list-none divide-y divide-edge overflow-hidden rounded-b-[var(--radius)] p-0';

/** A full-width row's focus ring, drawn inside so the list's clipping never hides it. */
export const ROW_FOCUS = cn(focusRing, 'focus-visible:ring-inset focus-visible:ring-offset-0');

/** A row's padding, following the density's table cells. */
export const ROW_PAD = 'px-[var(--erp-cell-x,0.75rem)] py-[var(--erp-cell-y,0.6rem)]';
