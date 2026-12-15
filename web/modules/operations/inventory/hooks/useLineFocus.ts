import { useRef, type KeyboardEvent } from 'react';

/**
 * Moves between the count inputs of the lines shown: Enter or the down arrow
 * goes to the next line, the up arrow to the previous one.
 */
export function useLineFocus(visible: readonly { readonly key: string }[]) {
  const inputs = useRef(new Map<string, HTMLInputElement>());

  const register = (key: string, el: HTMLInputElement | null) => {
    if (el) inputs.current.set(key, el);
    else inputs.current.delete(key);
  };

  const scrollTo = (key: string) => inputs.current.get(key)?.scrollIntoView({ block: 'nearest' });

  const focusLine = (key: string) => {
    const el = inputs.current.get(key);
    el?.focus();
    el?.select();
    el?.scrollIntoView({ block: 'nearest' });
  };

  const moveFrom = (key: string, step: 1 | -1) => {
    const index = visible.findIndex((l) => l.key === key);
    const next = visible[index + step];
    if (next) focusLine(next.key);
  };

  const onKeyDown = (event: KeyboardEvent<HTMLInputElement>, key: string) => {
    if (event.key === 'Enter' || event.key === 'ArrowDown') {
      event.preventDefault();
      moveFrom(key, 1);
    } else if (event.key === 'ArrowUp') {
      event.preventDefault();
      moveFrom(key, -1);
    }
  };

  return { register, scrollTo, focusLine, moveFrom, onKeyDown };
}
