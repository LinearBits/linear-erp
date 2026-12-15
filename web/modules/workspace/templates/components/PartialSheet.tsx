import { chromeText, cn, focusRing } from '@linearbits/sdk/ui';
import { Sheet } from '@erp/components/Sheet';
import type { PartialRow } from '../lib/catalog';

export function PartialSheet({
  partial,
  onClose,
}: {
  readonly partial: PartialRow | null;
  readonly onClose: () => void;
}) {
  return (
    <Sheet
      open={partial !== null}
      onClose={onClose}
      title={partial?.name ?? 'Partial'}
      subtitle={partial?.description}
    >
      <pre
        role="region"
        tabIndex={0}
        aria-label="Partial markup"
        className={cn(
          focusRing,
          chromeText.xs,
          'max-h-[75vh] overflow-auto rounded-[var(--radius)] border border-edge bg-panel2 p-3 font-mono whitespace-pre text-ink',
        )}
      >
        {partial?.content || 'This partial is empty.'}
      </pre>
    </Sheet>
  );
}
