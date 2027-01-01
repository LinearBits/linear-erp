import {
  ArrowRightIcon,
  Building2Icon,
  CalendarCheckIcon,
  CircleUserIcon,
  PackageIcon,
  ShieldCheckIcon,
  ShoppingBagIcon,
  UsersIcon,
  WalletIcon,
} from 'lucide-react';
import type { LucideIcon } from 'lucide-react';
import { hueForCategory } from '@linearbits/sdk';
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
  readonly category: 'Sales' | 'People' | 'Workspace' | 'Operations';
  /** Somebody is waiting for this. */
  readonly waiting?: boolean;
}

const WAITING = {
  till: { icon: ShieldCheckIcon, hint: 'A cashier is waiting for your answer', category: 'Sales' },
  leave: { icon: CalendarCheckIcon, hint: 'Waiting for your decision', category: 'People' },
} as const;

/** Where this person's day starts: what waits for them, role-tailored work, the till, and their own hours and leave. */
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
      category: 'Sales',
    });
  }
  if (can('pos:approve') && open('pos', 'tills')) {
    tiles.push({
      href: erpModulePath('pos', 'tills'),
      icon: WalletIcon,
      title: 'Open tills',
      hint: 'Who is selling, and closing a drawer',
      category: 'Sales',
    });
  }
  if (can('user:create') && open('access', 'people')) {
    tiles.push({
      href: erpModulePath('access', 'people'),
      icon: UsersIcon,
      title: 'People & roles',
      hint: 'Add admins, employees, cashiers, and manage permissions',
      category: 'Workspace',
    });
  }
  if (can('user:create') && open('access', 'directory')) {
    tiles.push({
      href: erpModulePath('access', 'directory'),
      icon: Building2Icon,
      title: 'Companies',
      hint: 'Switch between shops and review company profiles',
      category: 'Workspace',
    });
  }
  if (can('inventory:adjust') && !can('user:create') && open('catalog', '')) {
    tiles.push({
      href: erpModulePath('catalog'),
      icon: PackageIcon,
      title: 'Products & stock',
      hint: 'Browse categories, variants, and inventory levels',
      category: 'Operations',
    });
  }
  if (open('hr', 'me')) {
    tiles.push({
      href: erpModulePath('hr', 'me'),
      icon: CircleUserIcon,
      title: 'My work',
      hint: 'Clock in, shifts, leave, and payslips',
      category: 'People',
    });
  }
  return tiles;
}

export function ErpHomeStart() {
  const tiles = useStartTiles();
  if (!tiles.length) return null;
  return (
    <section aria-labelledby="erp-home-start" className="flex flex-col gap-2">
      <h2 id="erp-home-start" className="heading-meta text-foreground-light">
        Start here
      </h2>
      <ul className="grid grid-cols-[repeat(auto-fit,minmax(min(100%,15rem),1fr))] gap-2">
        {tiles.map(({ href, icon: Icon, title, hint, category, waiting }) => (
          <li key={href}>
            <ErpScreenLink
              href={href}
              data-erp-hue={hueForCategory(category)}
              className={cn(
                'erp-card group flex h-full min-h-14 items-center gap-3 border px-3 py-2.5 active:scale-[0.99]',
                waiting && 'border-border-brand',
              )}
            >
              <span
                aria-hidden="true"
                className={cn(
                  'erp-chip size-8 shrink-0 transition-[border-color,color,background-color] duration-150',
                  waiting
                    ? 'border-border-brand bg-primary-solid text-primary-solid-foreground'
                    : 'group-hover:border-[var(--eh-line)] group-hover:bg-[var(--eh-soft-2)] group-hover:text-[var(--eh-ink)]',
                )}
              >
                <Icon className="size-4" strokeWidth={1.6} />
              </span>
              <span className="min-w-0 flex-1">
                <span
                  dir="auto"
                  className="block text-[14px] leading-snug font-medium tracking-[-0.01em] text-foreground"
                >
                  {title}
                </span>
                <span
                  dir="auto"
                  className={cn(chromeText.xs, 'line-clamp-2 text-foreground-light')}
                >
                  {hint}
                </span>
              </span>
              <ArrowRightIcon
                aria-hidden="true"
                className="size-3.5 shrink-0 text-foreground-lighter opacity-60 transition-[opacity,transform,color] duration-150 ease-[cubic-bezier(0.23,1,0.32,1)] group-hover:translate-x-0.5 group-hover:text-[var(--eh-ink)] group-hover:opacity-100 motion-reduce:transition-none rtl:-scale-x-100 rtl:group-hover:-translate-x-0.5"
              />
            </ErpScreenLink>
          </li>
        ))}
      </ul>
    </section>
  );
}
