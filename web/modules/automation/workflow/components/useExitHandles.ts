import { useEffect, useRef } from 'react';
import { useUpdateNodeInternals } from '@xyflow/react';

/**
 * Lets the wires of a step follow its exits when `exits` changes. The canvas
 * itself measures every step once it is drawn; asking here on the first render
 * would come before that, and the canvas would open on this one step.
 */
export function useExitHandles(id: string, exits: string) {
  const measureAgain = useUpdateNodeInternals();
  const known = useRef(exits);
  useEffect(() => {
    if (known.current === exits) return;
    known.current = exits;
    measureAgain(id);
  }, [id, exits, measureAgain]);
}
