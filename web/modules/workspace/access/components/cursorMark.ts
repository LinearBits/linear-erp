import type { useListCursor } from '@erp/components/pageKeys';

/** What `useListCursor().rowProps(key)` puts on a card: `data-active` and the scroll-into-view ref. */
export type CursorMark = ReturnType<ReturnType<typeof useListCursor>['rowProps']>;
