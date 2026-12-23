import { chromeText, cn } from '@linearbits/sdk/ui';

/** "Bin A-3" under an item, where the warehouse keeps it; nothing when that is not set. */
export function BinNote({ bin, className }: { readonly bin: string; readonly className?: string }) {
  return bin ? (
    <span className={cn(chromeText.xs, 'text-ink2', className)}>{`Bin ${bin}`}</span>
  ) : null;
}
