import {
  ArrowRightIcon,
  CalendarCheckIcon,
  CircleUserIcon,
  ShieldCheckIcon,
  ShoppingBagIcon,
  WalletIcon,
} from 'lucide-react';
import type { LucideIcon } from 'lucide-react';
import { chromeText, cn } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { useErpCan } from '@erp/hooks/useErpSession';
import { ErpScreenLink } from './ErpScreenLink';
import { useScreenOpen, useWaitingApprovals } from './waitingApprovals';

interface StartTile {
  readonly href: string;
  readonly icon: LucideIcon;
  readonly title: string;
  readonly hint: string;
  /** Somebody is waiting for this. */
  readonly waiting?: boolean;
}

const WAITING = {
  till: { icon: ShieldCheckIcon, hint: 'A cashier is waiting for your answer' },
  leave: { icon: CalendarCheckIcon, hint: 'Waiting for your decision' },
} as const;

/** Where this person's day starts: what waits for them, the till, and their own hours and leave. */
export function useStartTiles(): readonly StartTile[] {
  const open = useScreenOpen();
  const can = useErpCan();
  const waiting = useWaitingApprovals();
  const tiles: StartTile[] = waiting.map((entry) => ({
    href: entry.href,
    title: entry.label,
    waiting: true,
    ...WAITING[entry.id],
  }));
  if (open('pos', 'sell')) {
    tiles.push({
      href: erpModulePath('pos', 'sell'),
      icon: ShoppingBagIcon,
      title: 'Sell',
      hint: 'Open the till and ring up a sale',
    });
  }
  if (can('pos:approve') && open('pos', 'tills')) {
    tiles.push({
      href: erpModulePath('pos', 'tills'),
      icon: WalletIcon,
      title: 'Open tills',
      hint: 'Who is selling, and closing a drawer',
    });
  }
  if (open('hr', 'me')) {
    tiles.push({
      href: erpModulePath('hr', 'me'),
      icon: CircleUserIcon,
      title: 'My work',
      hint: 'Clock in, shifts, leave, and payslips',
    });
  }
  return tiles;
}

export function ErpHomeStart() {
  const tiles = useStartTiles();
  if (!tiles.length) return null;
  return (
    <section aria-labelledby="erp-home-start" className="flex flex-col gap-2.5">
      <h2 id="erp-home-start" className="heading-meta text-foreground-light">
        Start here
      </h2>
      <ul className="grid grid-cols-[repeat(auto-fill,minmax(min(100%,15rem),1fr))] gap-2">
        {tiles.map(({ href, icon: Icon, title, hint, waiting }) => (
          <li key={href}>
            <ErpScreenLink
              href={href}
              className={cn(
                'erp-card group flex h-full min-h-16 items-center gap-3 rounded-[var(--radius)] border bg-surface-100 px-4 py-3 transition-colors hover:bg-surface-200 active:scale-[0.99]',
                waiting
                  ? 'border-border-brand'
                  : 'border-border-default hover:border-border-control-hover',
              )}
            >
              <span
                aria-hidden="true"
                className={cn(
                  'grid size-9 shrink-0 place-items-center rounded-[var(--radius)] border',
                  waiting
                    ? 'border-border-brand bg-primary-solid text-primary-solid-foreground'
                    : 'border-border-default bg-surface-75 text-foreground-light',
                )}
              >
                <Icon className="size-[18px]" strokeWidth={1.5} />
              </span>
              <span className="min-w-0 flex-1">
                <span className="block text-base font-medium text-foreground">{title}</span>
                <span className={cn(chromeText.xs, 'block text-foreground-light')}>{hint}</span>
              </span>
              <ArrowRightIcon
                aria-hidden="true"
                className="size-4 shrink-0 text-foreground-lighter transition-colors group-hover:text-foreground rtl:-scale-x-100"
              />
            </ErpScreenLink>
          </li>
        ))}
      </ul>
    </section>
  );
}
