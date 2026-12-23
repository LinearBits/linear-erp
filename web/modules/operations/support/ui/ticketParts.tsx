import { LockIcon } from 'lucide-react';
import { chromeText, cn, Meter } from '@linearbits/sdk/ui';
import { hueForName, initialsOf } from '@linearbits/sdk';
import { formatCount } from '@erp/kit/format';
import { Timestamp } from '@erp/components/Timestamp';
import { SLA_TONE, type SlaClock } from '../lib/sla';
import type { ThreadEntry } from '../lib/thread';

const CLOCK_TEXT = { bad: 'text-bad', warn: 'text-warn', good: 'text-good', neutral: 'text-ink2' };

/** One service clock: how much of its target is used, and what is left. */
export function SlaRow({ title, clock }: { readonly title: string; readonly clock: SlaClock }) {
  const tone = SLA_TONE[clock.state];
  return (
    <div className="flex flex-col gap-1">
      <div className="flex items-baseline gap-2">
        <span className={cn(chromeText.sm, 'min-w-0 flex-1 font-medium text-ink')}>{title}</span>
        <span className={cn(chromeText.xs, 'erp-num font-semibold', CLOCK_TEXT[tone])}>
          {clock.label}
        </span>
      </div>
      <Meter
        value={Math.min(1, clock.used)}
        max={1}
        tone={tone === 'neutral' ? 'accent' : tone}
        height={4}
        label={`${title}: ${clock.label}`}
      />
      <span
        className={cn(chromeText.xs, 'text-ink3')}
      >{`Target ${formatCount(clock.targetHours)} h`}</span>
    </div>
  );
}

/** One message of the conversation: the request on the left, replies and notes on the right. */
export function Bubble({
  entry,
  author,
  customer,
}: {
  readonly entry: ThreadEntry;
  readonly author: string;
  readonly customer: string;
}) {
  const who = entry.kind === 'request' ? customer || 'Customer' : author || 'Staff';
  return (
    <li
      className={cn(
        'flex gap-2.5',
        entry.kind === 'request' ? 'pe-6 sm:pe-16' : 'ps-6 sm:ps-16',
        entry.archived && 'opacity-60',
      )}
    >
      <span
        aria-hidden="true"
        data-erp-hue={hueForName(who)}
        className={cn(
          chromeText.xs,
          'grid size-7 shrink-0 place-items-center rounded-full bg-[image:var(--eh-grad)] font-semibold text-[var(--eh-contrast)]',
          entry.kind !== 'request' && 'order-last',
        )}
      >
        {initialsOf(who)}
      </span>
      <div
        className={cn(
          'flex min-w-0 flex-1 flex-col gap-1 rounded-[var(--radius)] border px-3 py-2',
          entry.kind === 'request' && 'border-edge bg-panel',
          entry.kind === 'reply' && 'border-[var(--eh-line)] bg-[var(--eh-soft)]',
          entry.kind === 'note' && 'border-dashed border-edge2 bg-warnbg',
        )}
      >
        <p className={cn(chromeText.xs, 'flex flex-wrap items-center gap-x-2 gap-y-0.5 text-ink3')}>
          <span className="font-semibold text-ink">{who}</span>
          {entry.kind === 'request' && <span>opened the request</span>}
          {entry.kind === 'note' && (
            <span className="inline-flex items-center gap-1 font-medium text-warn">
              <LockIcon aria-hidden="true" className="size-3" />
              Internal note
            </span>
          )}
          {entry.archived && <span>Archived</span>}
          <Timestamp value={entry.at} className="ms-auto tabular-nums" />
        </p>
        <p className={cn(chromeText.sm, 'break-words whitespace-pre-wrap text-ink')}>
          {entry.body || (entry.kind === 'request' ? 'No details were given.' : '')}
        </p>
      </div>
    </li>
  );
}
