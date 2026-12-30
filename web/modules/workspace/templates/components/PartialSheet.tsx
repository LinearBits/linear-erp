import { Btn, chromeText, cn, focusRing } from '@linearbits/sdk/ui';
import { CopyButton } from '@erp/components/CopyButton';
import { Sheet } from '@erp/components/Sheet';
import { partialsUsed, type PartialRow } from '../lib/catalog';

export function PartialSheet({
  partial,
  rows,
  onOpen,
  onClose,
}: {
  readonly partial: PartialRow | null;
  readonly rows: readonly PartialRow[];
  readonly onOpen: (id: string) => void;
  readonly onClose: () => void;
}) {
  const dependencies = partialsUsed(partial?.content ?? '');
  const byName = new Map(rows.map((row) => [row.name, row]));
  return (
    <Sheet
      open={partial !== null}
      onClose={onClose}
      title={partial?.name ?? 'Partial'}
      subtitle={partial?.description}
    >
      {partial && (
        <div className="mb-3 flex flex-wrap items-center gap-2">
          <CopyButton value={`{{> ${partial.name}}}`} text="Copy include" />
          {partial.content && <CopyButton value={partial.content} text="Copy markup" />}
        </div>
      )}
      {dependencies.length > 0 && (
        <div className={cn(chromeText.sm, 'mb-3 flex flex-wrap items-center gap-2 text-ink2')}>
          <span>Includes</span>
          {dependencies.map((name) => {
            const target = byName.get(name);
            return target && target.id !== partial?.id ? (
              <Btn key={name} variant="quiet" size="xs" onClick={() => onOpen(target.id)}>
                {name}
              </Btn>
            ) : (
              <span key={name}>
                {name}
                {target ? ' (this partial)' : ' (unavailable)'}
              </span>
            );
          })}
        </div>
      )}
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
