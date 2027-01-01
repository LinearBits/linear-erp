import { chromeText, cn, focusRing, INPUT_CLS } from '@linearbits/sdk/ui';
import {
  BlocksIcon,
  Building2Icon,
  CalendarDaysIcon,
  CreditCardIcon,
  DatabaseIcon,
  FlagIcon,
  HeartPulseIcon,
  LayoutTemplateIcon,
  MailWarningIcon,
  MegaphoneIcon,
  ScrollTextIcon,
  ShieldCheckIcon,
  UsersIcon,
} from 'lucide-react';

const SECTIONS = [
  {
    title: 'Workspace access',
    tabs: [
      { value: 'tenants', label: 'Tenants', icon: Building2Icon },
      { value: 'users', label: 'Users', icon: UsersIcon },
      { value: 'governance', label: 'Audit and access', icon: ShieldCheckIcon },
    ],
  },
  {
    title: 'Configuration',
    tabs: [
      { value: 'billing', label: 'Billing and plans', icon: CreditCardIcon },
      { value: 'plugins', label: 'Tenant modules', icon: BlocksIcon },
      { value: 'flags', label: 'Feature flags', icon: FlagIcon },
      { value: 'templates', label: 'Templates and settings', icon: LayoutTemplateIcon },
      { value: 'tools', label: 'Data and packs', icon: DatabaseIcon },
    ],
  },
  {
    title: 'Operations',
    tabs: [
      { value: 'logs', label: 'Logs', icon: ScrollTextIcon },
      { value: 'dlq', label: 'DLQ', icon: MailWarningIcon },
      { value: 'announcements', label: 'Announcements', icon: MegaphoneIcon },
      { value: 'demos', label: 'Demo requests', icon: CalendarDaysIcon },
      { value: 'health', label: 'Health', icon: HeartPulseIcon },
    ],
  },
] as const;
const TABS = SECTIONS.map(({ tabs }) => tabs).flat();

export type ErpPlatformTab = (typeof SECTIONS)[number]['tabs'][number]['value'];

export function isErpPlatformTab(value: string | null | undefined): value is ErpPlatformTab {
  return TABS.some((tab) => tab.value === value);
}

export function PlatformSections({
  value,
  onChange,
}: {
  readonly value: ErpPlatformTab;
  readonly onChange: (tab: ErpPlatformTab) => void;
}) {
  const CurrentIcon = TABS.find((tab) => tab.value === value)?.icon;
  return (
    <div className="@container/platform-sections">
      <label className="flex min-w-0 flex-col gap-1.5 text-sm font-medium text-ink2 @min-[54rem]/platform-sections:hidden">
        <span className="inline-flex items-center gap-1.5">
          {CurrentIcon && <CurrentIcon aria-hidden="true" className="size-4 shrink-0" />}
          Platform admin sections
        </span>
        <select
          value={value}
          onChange={(event) => {
            if (isErpPlatformTab(event.target.value)) onChange(event.target.value);
          }}
          className={cn(INPUT_CLS, 'erp-select min-h-11 w-full')}
        >
          {SECTIONS.map(({ title, tabs }) => (
            <optgroup key={title} label={title}>
              {tabs.map((tab) => (
                <option key={tab.value} value={tab.value}>
                  {tab.label}
                </option>
              ))}
            </optgroup>
          ))}
        </select>
      </label>
      <nav
        aria-label="Platform admin sections"
        className="hidden grid-cols-[1fr_1.5fr_1.5fr] divide-x divide-border-muted rounded-[var(--radius)] border border-border-default bg-surface-100 @min-[54rem]/platform-sections:grid"
      >
        {SECTIONS.map(({ title, tabs }) => (
          <div key={title} role="group" aria-label={title} className="min-w-0 space-y-1.5 p-3">
            <p className="heading-meta m-0 px-2 text-foreground-lighter">{title}</p>
            <div className="flex flex-wrap gap-0.5">
              {tabs.map((tab) => (
                <button
                  tabIndex={0}
                  key={tab.value}
                  type="button"
                  aria-current={tab.value === value ? 'page' : undefined}
                  className={cn(
                    chromeText.xs,
                    focusRing,
                    'inline-flex min-h-8 items-center gap-1.5 rounded-[var(--radius)] px-2 font-medium transition-colors',
                    tab.value === value
                      ? 'bg-surface-200 text-foreground'
                      : 'text-foreground-light hover:bg-surface-200/70 hover:text-foreground',
                  )}
                  onClick={() => onChange(tab.value)}
                >
                  <tab.icon
                    aria-hidden="true"
                    strokeWidth={1.5}
                    className={cn(
                      'size-3.5 shrink-0',
                      tab.value === value ? 'text-accent' : 'text-foreground-lighter',
                    )}
                  />
                  {tab.label}
                </button>
              ))}
            </div>
          </div>
        ))}
      </nav>
    </div>
  );
}
