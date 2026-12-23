import { CalendarXIcon } from 'lucide-react';
import { Btn, EmptyState, Skeleton } from '@linearbits/sdk/ui';
import { LoadFailed } from '@erp/components/HubParts';

export function WidgetSkeleton({ rows = 4 }: { readonly rows?: number }) {
  return (
    <div className="flex flex-col gap-2" aria-hidden="true">
      {Array.from({ length: rows }, (_, i) => (
        <Skeleton key={i} className="h-6" />
      ))}
    </div>
  );
}

/** A widget whose read failed: the kit's load failure, drawn flat inside the widget frame. */
export function WidgetError({
  title = 'Could not load',
  message,
  onRetry,
  quiet = false,
}: {
  readonly title?: string;
  readonly message: string | null | undefined;
  readonly onRetry: () => void;
  /** Another widget already raised the same failure: a polite status instead of an alert. */
  readonly quiet?: boolean | undefined;
}) {
  return <LoadFailed title={title} error={message} onRetry={onRetry} bare quiet={quiet} />;
}

export function NoSalesInPeriod({
  longerLabel,
  onLonger,
}: {
  /** The next longer period ("90 days"), offered as the way forward. */
  readonly longerLabel?: string | undefined;
  readonly onLonger?: (() => void) | undefined;
}) {
  return (
    <EmptyState
      icon={<CalendarXIcon />}
      title="No sales in this period"
      hint="Try a longer period, or check back after the next sale."
      action={
        longerLabel && onLonger ? (
          <Btn variant="ghost" onClick={onLonger}>
            Show {longerLabel}
          </Btn>
        ) : undefined
      }
    />
  );
}
