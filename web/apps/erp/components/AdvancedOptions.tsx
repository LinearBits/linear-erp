import { useLayoutEffect, useRef, type ReactNode } from 'react';
import { Accordion, AccordionItem } from '@linearbits/sdk/ui';

/**
 * A form's rare fields, folded under one row. The row opens by itself each
 * time `reveal` becomes a new truthy value: a folded field that holds
 * something, or a problem in one that needs correcting.
 */
export function AdvancedOptions({
  reveal,
  children,
}: {
  readonly reveal: unknown;
  readonly children: ReactNode;
}) {
  const ref = useRef<HTMLDivElement>(null);
  const open = () => {
    const row = ref.current?.querySelector('details');
    if (row) row.open = true;
  };
  useLayoutEffect(() => {
    if (reveal) open();
  }, [reveal]);
  return (
    // The browser cannot focus, or explain, an invalid field that is folded away.
    <div ref={ref} className="mt-3" onInvalidCapture={open}>
      <Accordion>
        <AccordionItem title="Advanced options">{children}</AccordionItem>
      </Accordion>
    </div>
  );
}
