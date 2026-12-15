import { useCallback, useState, type ReactNode } from 'react';
import { createPortal } from 'react-dom';

/**
 * Keeps `content` mounted while the place it shows in comes and goes. The kit's
 * SplitView unmounts a hidden inspector, which would throw away unsaved notes,
 * a half-typed question and scorecard edits. `content` renders once through a
 * portal into a node this hook owns (render `kept` anywhere in the page);
 * `slot` only moves that node into wherever it is placed.
 */
export function useKeptMounted(content: ReactNode): {
  readonly kept: ReactNode;
  readonly slot: ReactNode;
} {
  const [host] = useState(() => document.createElement('div'));
  const attach = useCallback(
    (slot: HTMLDivElement | null) => {
      if (slot && host.parentNode !== slot) slot.appendChild(host);
    },
    [host],
  );
  return { kept: createPortal(content, host), slot: <div ref={attach} /> };
}
