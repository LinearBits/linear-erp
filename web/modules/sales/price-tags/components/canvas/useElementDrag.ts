import { useCallback, useRef } from 'react';
import { pxToMm } from '../../lib/units';

export interface DragCallbacks {
  onStart?: (() => void) | undefined;
  onMove(dxMm: number, dyMm: number, event: PointerEvent): void;
  onEnd?: ((moved: boolean) => void) | undefined;
}

/**
 * Pointer-capture drag that reports deltas in label millimetres. The caller
 * supplies the current canvas zoom so screen pixels convert correctly.
 */
export function usePointerDragMm(getZoom: () => number) {
  const active = useRef<{
    pointerId: number;
    startX: number;
    startY: number;
    moved: boolean;
    callbacks: DragCallbacks;
  } | null>(null);

  const begin = useCallback(
    (event: React.PointerEvent, callbacks: DragCallbacks) => {
      if (event.button !== 0) return;
      event.stopPropagation();
      const target = event.currentTarget as HTMLElement;
      // Capture can legitimately fail (pointer already lifted, synthetic events);
      // the drag still works through bubbling listeners on the target.
      try {
        target.setPointerCapture(event.pointerId);
      } catch {
        /* noop */
      }

      active.current = {
        pointerId: event.pointerId,
        startX: event.clientX,
        startY: event.clientY,
        moved: false,
        callbacks,
      };
      callbacks.onStart?.();

      const handleMove = (moveEvent: PointerEvent) => {
        const state = active.current;
        if (!state || moveEvent.pointerId !== state.pointerId) return;
        const zoom = Math.max(getZoom(), 0.01);
        const dxMm = pxToMm(moveEvent.clientX - state.startX, zoom);
        const dyMm = pxToMm(moveEvent.clientY - state.startY, zoom);
        if (!state.moved && (Math.abs(dxMm) > 0.05 || Math.abs(dyMm) > 0.05)) state.moved = true;
        state.callbacks.onMove(dxMm, dyMm, moveEvent);
      };

      const finish = (endEvent: PointerEvent) => {
        const state = active.current;
        if (!state || endEvent.pointerId !== state.pointerId) return;
        active.current = null;
        try {
          target.releasePointerCapture(endEvent.pointerId);
        } catch {
          /* noop */
        }
        target.removeEventListener('pointermove', handleMove);
        target.removeEventListener('pointerup', finish);
        target.removeEventListener('pointercancel', finish);
        state.callbacks.onEnd?.(state.moved);
      };

      target.addEventListener('pointermove', handleMove);
      target.addEventListener('pointerup', finish);
      target.addEventListener('pointercancel', finish);
    },
    [getZoom],
  );

  return begin;
}
