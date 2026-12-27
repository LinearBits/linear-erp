import { useRef } from 'react';

type TextControl = HTMLInputElement | HTMLTextAreaElement;

/** Puts text where the cursor stands in a field, and the cursor behind it. */
export function useInsertAtCursor(value: string, onChange: (value: string) => void) {
  const control = useRef<TextControl | null>(null);
  const insert = (text: string) => {
    const from = control.current?.selectionStart ?? value.length;
    const to = control.current?.selectionEnd ?? from;
    onChange(`${value.slice(0, from)}${text}${value.slice(to)}`);
    const caret = from + text.length;
    window.requestAnimationFrame(() => {
      control.current?.focus();
      control.current?.setSelectionRange(caret, caret);
    });
  };
  const ref = (element: TextControl | null) => {
    control.current = element;
  };
  return { ref, insert };
}
