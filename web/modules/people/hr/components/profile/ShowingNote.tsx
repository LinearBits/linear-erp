import { chromeText, cn } from '@linearbits/sdk/ui';
import { showingOf } from '@erp/kit/format';

/** "Showing 24 of 60 payslips." under a list cut to its first page; nothing once every one shows. */
export function ShowingNote({
  shown,
  total,
  one,
  many,
  className,
}: {
  readonly shown: number;
  readonly total: number;
  readonly one: string;
  readonly many?: string | undefined;
  readonly className?: string | undefined;
}) {
  if (shown >= total) return null;
  return (
    <p className={cn(chromeText.xs, 'text-ink3 tabular-nums', className)}>
      {`${showingOf(shown, total, one, many)}.`}
    </p>
  );
}
