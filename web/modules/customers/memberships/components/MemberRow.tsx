import type { ReactNode } from 'react';
import { Link } from 'react-router-dom';
import { Btn, chromeText, cn, focusRing } from '@linearbits/sdk/ui';
import { showingOf } from '@erp/kit/format';
import { Monogram } from '@erp/components/CommerceBlocks';

/** One member in a hub list: monogram, name and number, a date, and an optional step. */
export function MemberRow({
  id,
  name,
  number,
  to,
  meta,
  step,
}: {
  /** The member's id: the row's key, so focus can move to its neighbour once it leaves. */
  readonly id: string;
  readonly name: string;
  readonly number: string;
  readonly to: string;
  readonly meta: ReactNode;
  /** What to do about the member from here. */
  readonly step?:
    | {
        readonly label: string;
        readonly run: () => void;
        readonly busy?: boolean;
        readonly disabled?: boolean;
      }
    | undefined;
}) {
  return (
    <li data-row-key={id} className="flex items-center gap-2 rounded px-1.5 py-1.5 hover:bg-panel2">
      <Monogram name={name} size="sm" />
      <Link to={to} className={cn(focusRing, 'min-w-0 flex-1 rounded')}>
        <span className={cn(chromeText.sm, 'block truncate text-ink')}>{name}</span>
        <span className={cn(chromeText.xs, 'block truncate text-ink3')}>{number}</span>
      </Link>
      {meta && <span className={cn(chromeText.xs, 'erp-num shrink-0 text-ink3')}>{meta}</span>}
      {step && (
        <Btn
          variant="ghost"
          loading={step.busy ?? false}
          disabled={step.disabled && !step.busy}
          onClick={step.run}
          aria-label={`${step.label} ${name}`}
          data-print="hide"
        >
          {step.label}
        </Btn>
      )}
    </li>
  );
}

/**
 * A hub list of members, saying how many of them it shows when the section's
 * count is larger than the rows listed.
 */
export function MemberList({
  label,
  shown,
  total,
  children,
}: {
  readonly label: string;
  /** Rows listed. */
  readonly shown: number;
  /** Members the section counts. */
  readonly total: number;
  readonly children: ReactNode;
}) {
  return (
    <>
      <ul aria-label={label} className="flex flex-col">
        {children}
      </ul>
      {total > shown && (
        <p className={cn(chromeText.xs, 'px-1.5 pt-1 text-ink3')}>
          {`${showingOf(shown, total, 'member')}.`}
        </p>
      )}
    </>
  );
}
