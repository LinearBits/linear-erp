import { chromeText, cn, focusRing } from '@linearbits/sdk/ui';

/** A labelled, scrolling block of JSON or plain output (configs, query responses). */
export function JsonBlock({
  label,
  children,
  className,
}: {
  readonly label?: string | undefined;
  readonly children: string;
  /** Sets the block's height cap (a `max-h-*` class). */
  readonly className?: string | undefined;
}) {
  const block = (
    <pre
      tabIndex={0}
      className={cn(
        focusRing,
        'max-h-64 overflow-auto rounded-[var(--radius)] border border-edge bg-panel2/50 p-3 font-mono text-xs text-ink',
        className,
      )}
    >
      {children}
    </pre>
  );
  if (!label) return block;
  return (
    <div>
      <p className={cn(chromeText.xs, 'mb-1 font-medium text-ink3')}>{label}</p>
      {block}
    </div>
  );
}
