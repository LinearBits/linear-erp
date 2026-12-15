import { useNavigate } from 'react-router-dom';
import { chromeText, cn, Field, focusRing, Skeleton } from '@linearbits/sdk/ui';
import { showingOf } from '@erp/kit/format';
import { ErpStack } from '@erp/components/PageKit';
import { RefPicker } from '@erp/components/RefPicker';
import { Timestamp } from '@erp/components/Timestamp';
import { formatDate, profilePath } from '../lib/format';

/**
 * Pieces the customer screens share: a row that opens something, loading
 * rows, dates, how much of a list is shown, and the picker that opens a
 * profile.
 */

/** A list row that opens a record (rankings, new customers, the activity feed). */
export const ROW_LINK = cn(
  focusRing,
  'flex min-h-9 items-center gap-2.5 rounded-[calc(var(--radius)-2px)] px-1.5 py-1.5 hover:bg-panel2',
);

/** Placeholder rows while a short list loads. */
export function RowsSkeleton({
  count = 3,
  label = 'Loading',
  className,
  rowClassName = 'h-9',
}: {
  readonly count?: number;
  readonly label?: string;
  readonly className?: string | undefined;
  readonly rowClassName?: string;
}) {
  return (
    <ErpStack tight role="status" aria-label={label} className={className}>
      {Array.from({ length: count }, (_, i) => (
        <Skeleton key={i} className={cn('w-full', rowClassName)} />
      ))}
    </ErpStack>
  );
}

/** A date as a `<time>` with the full date as its tooltip; `empty` when there is none. */
export function DateText({
  value,
  empty = '—',
}: {
  readonly value: unknown;
  readonly empty?: string | undefined;
}) {
  return formatDate(value, '') ? <Timestamp value={value} show="date" /> : empty;
}

/** "Showing 8 of 23 customers" under a short list the server holds more of; nothing otherwise. */
export function CappedNote({
  shown,
  total,
  one,
  className,
}: {
  readonly shown: number;
  readonly total: number | undefined;
  readonly one: string;
  readonly className?: string | undefined;
}) {
  if (total === undefined || total <= shown) return null;
  return (
    <p className={cn(chromeText.xs, 'text-ink3', className)}>{showingOf(shown, total, one)}</p>
  );
}

/** Picks a customer and opens their profile; `slashFocus` makes `/` jump to it. */
export function FindCustomer({
  label,
  name,
  placeholder,
  slashFocus = false,
}: {
  readonly label: string;
  readonly name: string;
  readonly placeholder: string;
  readonly slashFocus?: boolean | undefined;
}) {
  const navigate = useNavigate();
  return (
    <Field label={label}>
      <RefPicker
        entity="Customer"
        name={name}
        label={label}
        value=""
        onChange={(id) => {
          if (id) void navigate(profilePath(id));
        }}
        placeholder={placeholder}
        slashFocus={slashFocus}
      />
    </Field>
  );
}
