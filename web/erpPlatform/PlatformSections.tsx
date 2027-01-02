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
    hue: 'indigo',
    tabs: [
      { value: 'tenants', label: 'Tenants', icon: Building2Icon },
      { value: 'users', label: 'Users', icon: UsersIcon },
      { value: 'governance', label: 'Audit and access', icon: ShieldCheckIcon },
    ],
  },
  {
    title: 'Configuration',
    hue: 'violet',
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
    hue: 'teal',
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
      <label className="flex min-w-0 items-center gap-2 text-sm font-medium text-ink2 @min-[54rem]/platform-sections:hidden">
        <span className="inline-flex items-center gap-1.5 text-[var(--eh-ink)]">
          {CurrentIcon && <CurrentIcon aria-hidden="true" className="size-4 shrink-0" />}
          <span className="sr-only">Platform admin sections</span>
        </span>
        <select
          value={value}
          onChange={(event) => {
            if (isErpPlatformTab(event.target.value)) onChange(event.target.value);
          }}
          className={cn(INPUT_CLS, 'erp-select min-h-11 w-full flex-1')}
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
        {SECTIONS.map(({ title, tabs, hue }) => (
          <div
            key={title}
            role="group"
            aria-label={title}
            data-erp-hue={hue}
            className="min-w-0 space-y-1 px-2 py-1.5"
          >
            <p className="m-0 px-2 text-[12px] font-semibold text-[var(--eh-ink)]">{title}</p>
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
                      ? 'bg-[var(--eh-soft-2)] text-[var(--eh-ink)]'
                      : 'text-foreground-light hover:bg-[var(--eh-soft)] hover:text-foreground',
                  )}
                  onClick={() => onChange(tab.value)}
                >
                  <tab.icon
                    aria-hidden="true"
                    strokeWidth={1.5}
                    className="size-3.5 shrink-0 text-[var(--eh-ink)]"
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
