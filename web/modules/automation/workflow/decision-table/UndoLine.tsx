import { Undo2Icon } from 'lucide-react';
import { Btn, chromeText, cn } from '@linearbits/sdk/ui';

/** Says what was just deleted, with the way to bring it back. */
export function UndoLine({
  text,
  onUndo,
}: {
  /** "Row 2 was deleted." */
  readonly text: string;
  readonly onUndo: () => void;
}) {
  return (
    <p
      className={cn(chromeText.xs, 'm-0 flex flex-wrap items-center gap-2 wrap-anywhere text-ink2')}
    >
      {text}
      <Btn
        size="xs"
        variant="quiet"
        icon={<Undo2Icon aria-hidden="true" className="size-3" />}
        onClick={onUndo}
      >
        Undo
      </Btn>
    </p>
  );
}
