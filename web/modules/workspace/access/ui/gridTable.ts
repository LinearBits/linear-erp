import { chromeText, cn } from '@linearbits/sdk/ui';

/**
 * Classes for the two-axis tables (roles × areas, people × roles): a sticky
 * header row and a sticky first column that keep their place while the body
 * scrolls both ways. Their layering stays inside the scroller, so the page's
 * sticky toolbar still floats above them; printed, the scroller unclips.
 */
export const GRID_SCROLL = 'isolate overflow-auto print:max-h-none print:overflow-visible';
export const GRID_TABLE = cn(chromeText.sm, 'w-full border-separate border-spacing-0');
export const GRID_CORNER = cn(
  chromeText.xs,
  'sticky start-0 top-0 z-20 min-w-[12rem] border-b border-edge bg-panel2 px-3 py-2 text-start font-medium text-ink3',
);
export const GRID_COLUMN =
  'sticky top-0 z-10 border-b border-s border-edge bg-panel2 px-2 py-1.5 text-start align-bottom';
export const GRID_ROW_HEAD =
  'sticky start-0 z-[5] border-b border-edge bg-panel px-3 py-1 text-start font-normal group-hover:bg-panel2';
export const GRID_CELL = 'border-b border-s border-edge px-2 py-1 group-hover:bg-panel2';
