import { useEffect, type KeyboardEvent as ReactKeyboardEvent, type RefObject } from 'react';
import { pageFromPathname } from '../components/app/appNavigation';
import { isTypingTarget } from '../lib/typingTarget';
import {
  readGalleryParams,
  galleryView,
  readGalleryTemplateId,
  recordedSheetState,
  withSheetState,
  writeGallerySearch,
  type GalleryFilter,
} from './galleryState';

export interface GalleryHistory {
  filter: GalleryFilter;
  query: string;
  templateId: string | null;
  view: ReturnType<typeof galleryView>;
  open: boolean;
}

export function readGalleryHistory(): GalleryHistory {
  const search = typeof window === 'undefined' ? '' : window.location.search;
  const templateId = readGalleryTemplateId(search);
  return {
    ...readGalleryParams(search),
    view: galleryView(search),
    templateId,
    open:
      typeof window !== 'undefined' &&
      (recordedSheetState(window.history.state) ?? Boolean(templateId)),
  };
}

export function useGalleryEffects({
  filter,
  view,
  query,
  activeId,
  defaultTemplateId,
  sheetVisible,
  sheetCloseRef,
  searchRef,
  onPopParams,
}: {
  filter: GalleryFilter;
  view: ReturnType<typeof galleryView>;
  query: string;
  activeId: string;
  defaultTemplateId: string;
  sheetVisible: boolean;
  sheetCloseRef: RefObject<HTMLButtonElement | null>;
  searchRef: RefObject<HTMLInputElement | null>;
  onPopParams(next: GalleryHistory): void;
}): void {
  useEffect(() => {
    const timer = window.setTimeout(() => {
      const page = pageFromPathname(window.location.pathname);
      if (page !== 'templates' && page !== 'labels') return;
      const next = writeGallerySearch(window.location.search, {
        ...view,
        filter,
        query,
        template: activeId === defaultTemplateId ? null : activeId,
      });
      if (next === window.location.search) return;
      window.history.replaceState(
        window.history.state,
        '',
        `${window.location.pathname}${next}${window.location.hash}`,
      );
    }, 150);
    return () => window.clearTimeout(timer);
  }, [filter, query, activeId, defaultTemplateId, view]);

  useEffect(() => {
    const handlePop = () => {
      const page = pageFromPathname(window.location.pathname);
      if (page !== 'templates' && page !== 'labels') return;
      onPopParams(readGalleryHistory());
    };
    window.addEventListener('popstate', handlePop);
    return () => window.removeEventListener('popstate', handlePop);
  }, [onPopParams]);

  // This history entry remembers the sheet, so a reload or Back/Forward
  // shows the gallery as the user left it.
  useEffect(() => {
    const page = pageFromPathname(window.location.pathname);
    if (page !== 'templates' && page !== 'labels') return;
    const state: unknown = window.history.state;
    if (recordedSheetState(state) === sheetVisible) return;
    window.history.replaceState(
      withSheetState(state, sheetVisible),
      '',
      `${window.location.pathname}${window.location.search}${window.location.hash}`,
    );
  }, [sheetVisible]);

  useEffect(() => {
    if (!sheetVisible) return;
    const previous = document.body.style.overflow;
    document.body.style.overflow = 'hidden';
    const frame = window.requestAnimationFrame(() => sheetCloseRef.current?.focus());
    return () => {
      window.cancelAnimationFrame(frame);
      document.body.style.overflow = previous;
    };
  }, [sheetVisible, sheetCloseRef]);

  useEffect(() => {
    if (sheetVisible) return;
    const handleKey = (event: KeyboardEvent) => {
      if (
        event.key !== '/' ||
        event.metaKey ||
        event.ctrlKey ||
        event.altKey ||
        isTypingTarget(event.target)
      ) {
        return;
      }
      event.preventDefault();
      searchRef.current?.focus();
      searchRef.current?.select();
    };
    document.addEventListener('keydown', handleKey);
    return () => document.removeEventListener('keydown', handleKey);
  }, [sheetVisible, searchRef]);
}

export function handleGallerySheetKeyDown(
  event: ReactKeyboardEvent<HTMLElement>,
  sheetVisible: boolean,
  detailEl: HTMLElement | null,
  onClose: () => void,
): void {
  if (!sheetVisible) return;
  if (event.key === 'Escape') {
    event.preventDefault();
    onClose();
    return;
  }
  if (event.key !== 'Tab' || !detailEl) return;
  const focusable = Array.from(
    detailEl.querySelectorAll<HTMLElement>('button:not([disabled]), select, input, [tabindex="0"]'),
  ).filter((element) => element.offsetParent !== null);
  if (focusable.length === 0) return;
  const first = focusable[0];
  const last = focusable[focusable.length - 1];
  if (event.shiftKey && document.activeElement === first) {
    event.preventDefault();
    last!.focus();
  } else if (!event.shiftKey && document.activeElement === last) {
    event.preventDefault();
    first!.focus();
  }
}
