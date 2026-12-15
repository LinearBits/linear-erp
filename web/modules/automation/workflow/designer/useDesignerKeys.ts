import { useEffect, useRef } from 'react';
import { isBehindModal, isTypingTarget } from '@erp/components/pageKeys';

type DesignerKey = 'save' | 'undo' | 'redo' | 'close' | 'fit';

/**
 * What a key press does on the canvas: ⌘S saves anywhere, ⌘Z / ⇧⌘Z undo and
 * redo outside fields, and the single keys (Esc, F) only while no field has
 * focus and no dialog is open. Shift F stays the ERP's focus mode; `?` opens
 * the designer's own sheet through `usePageKeys`, which the ERP's `?` leaves alone.
 */
export function designerKeyAction(
  event: Pick<
    KeyboardEvent,
    'key' | 'metaKey' | 'ctrlKey' | 'altKey' | 'shiftKey' | 'defaultPrevented'
  >,
  context: { readonly editable: boolean; readonly typing: boolean; readonly modalOpen: boolean },
): DesignerKey | null {
  const mod = event.metaKey || event.ctrlKey;
  const letter = typeof event.key === 'string' ? event.key.toLowerCase() : '';
  if (mod && letter === 's') return 'save';
  if (context.editable && mod && letter === 'z' && !context.typing) {
    return event.shiftKey ? 'redo' : 'undo';
  }
  if (mod || event.altKey || event.defaultPrevented || context.typing || context.modalOpen) {
    return null;
  }
  if (event.key === 'Escape') return 'close';
  if (letter === 'f' && !event.shiftKey) return 'fit';
  return null;
}

/**
 * The designer's keyboard shortcuts; the handlers are read on each key press.
 * They wait for the bubble phase, so a popup that handles Escape itself keeps it.
 */
export function useDesignerKeys(
  handlers: { readonly editable: boolean } & Readonly<Record<DesignerKey, () => void>>,
): void {
  const ref = useRef(handlers);
  useEffect(() => {
    ref.current = handlers;
  });
  useEffect(() => {
    const onKey = (event: KeyboardEvent) => {
      const current = ref.current;
      const action = designerKeyAction(event, {
        editable: current.editable,
        typing: isTypingTarget(event.target),
        modalOpen: isBehindModal(),
      });
      if (!action) return;
      if (action !== 'close' && action !== 'fit') event.preventDefault();
      current[action]();
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, []);
}
