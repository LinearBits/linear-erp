import { useEffect, useRef, useState } from 'react';
import type { LabelElement } from '../../lib/types';
import { containsArabic, getFont, resolveFontToken, resolveTextDirection } from '../../lib/fonts';
import { MM_TO_PX } from '../../lib/units';
import { useProjectStore } from '../../store/projectStore';
import { editorBackdrop } from './canvasChrome';
import { cycleCanvasSelection } from '../editor/useKeyboardShortcuts';

export function InlineTextEditor({
  nodeId,
  element,
  labelFill,
  onClose,
}: {
  nodeId: string;
  element: LabelElement & { type: 'text' };
  labelFill: string;
  onClose(): void;
}) {
  const updateElement = useProjectStore((state) => state.updateElement);
  const [value, setValue] = useState(element.content);
  const ref = useRef<HTMLTextAreaElement>(null);
  const valueRef = useRef(value);
  valueRef.current = value;
  const closedRef = useRef(false);
  const direction = resolveTextDirection(value, element.style.rtl);
  const font = getFont(resolveFontToken(element.style.fontToken, value));
  const textAlign =
    direction === 'rtl' && element.style.rtl === undefined && element.style.align === 'left'
      ? 'right'
      : element.style.align;

  useEffect(() => {
    ref.current?.focus();
    ref.current?.select();
  }, []);

  // Unmount without blur (background pointerdown, viewport culling) must still
  // commit the pending text unless the edit was explicitly discarded.
  useEffect(() => {
    return () => {
      if (!closedRef.current && valueRef.current !== element.content) {
        updateElement(nodeId, element.id, { content: valueRef.current });
      }
    };
    // Mount-only: commits pending text on unmount.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  const save = () => {
    // Committing moves focus out, so blur arrives after an Enter or Tab save
    // and after an Escape discard; neither may write the text a second time.
    if (closedRef.current) return;
    closedRef.current = true;
    if (value !== element.content) {
      updateElement(nodeId, element.id, { content: value });
    }
    onClose();
  };

  return (
    <textarea
      ref={ref}
      className="element-layer__editor nodrag nopan nowheel"
      value={value}
      style={{
        left: element.frame.xMm * MM_TO_PX,
        top: element.frame.yMm * MM_TO_PX,
        width: Math.max(60, element.frame.wMm * MM_TO_PX),
        height: Math.max(28, element.frame.hMm * MM_TO_PX),
        direction,
        fontFamily: font.cssStack,
        fontWeight: element.style.weight,
        fontStyle: element.style.italic ? 'italic' : 'normal',
        lineHeight: element.style.lineHeight,
        color: element.style.color,
        background: editorBackdrop(element.style.color, labelFill),
        textAlign,
        unicodeBidi: 'plaintext',
      }}
      dir={direction}
      lang={containsArabic(value) ? 'ar' : undefined}
      onChange={(event) => setValue(event.target.value)}
      onBlur={save}
      onKeyDown={(event) => {
        event.stopPropagation();
        if (event.key === 'Enter' && !event.shiftKey) {
          event.preventDefault();
          save();
        }
        if (event.key === 'Escape') {
          event.preventDefault();
          closedRef.current = true;
          onClose();
        }
        // Native Tab would leave the design for the zoom buttons; on the canvas
        // Tab commits the text and steps to the next element instead.
        if (event.key === 'Tab' && !event.metaKey && !event.ctrlKey) {
          event.preventDefault();
          save();
          cycleCanvasSelection(event.shiftKey ? -1 : 1);
        }
      }}
      onPointerDown={(event) => event.stopPropagation()}
    />
  );
}
