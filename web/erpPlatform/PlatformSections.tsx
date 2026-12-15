import { chromeText, cn, focusRing, INPUT_CLS } from '@linearbits/sdk/ui';

const SECTIONS = [
  {
    title: 'Workspace access',
    tabs: [
      { value: 'tenants', label: 'Tenants' },
      { value: 'users', label: 'Users' },
      { value: 'governance', label: 'Audit & RBAC' },
    ],
  },
  {
    title: 'Configuration',
    tabs: [
      { value: 'billing', label: 'Billing & Plans' },
      { value: 'plugins', label: 'Tenant Modules' },
      { value: 'flags', label: 'Feature Flags' },
      { value: 'templates', label: 'Templates & Config' },
      { value: 'tools', label: 'Data & Packs' },
    ],
  },
  {
    title: 'Operations',
    tabs: [
      { value: 'logs', label: 'Logs Console' },
      { value: 'dlq', label: 'DLQ' },
      { value: 'announcements', label: 'Announcements' },
      { value: 'demos', label: 'Demo requests' },
      { value: 'health', label: 'Health & DB' },
    ],
  },
] as const;

export type ErpPlatformTab = (typeof SECTIONS)[number]['tabs'][number]['value'];

export function isErpPlatformTab(value: string | null | undefined): value is ErpPlatformTab {
  return SECTIONS.some(({ tabs }) => tabs.some((tab) => tab.value === value));
}

export function PlatformSections({
  value,
  onChange,
}: {
  readonly value: ErpPlatformTab;
  readonly onChange: (tab: ErpPlatformTab) => void;
}) {
  return (
    <div className="@container/platform-sections">
      <label className="flex min-w-0 flex-col gap-1.5 text-sm font-medium text-ink2 @min-[54rem]/platform-sections:hidden">
        Platform admin sections
        <select
          value={value}
          onChange={(event) => {
            if (isErpPlatformTab(event.target.value)) onChange(event.target.value);
          }}
          className={cn(INPUT_CLS, 'min-h-11 w-full')}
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
        className="hidden grid-cols-[1fr_1.5fr_1.5fr] divide-x divide-edge rounded-[var(--radius)] border border-edge bg-panel @min-[54rem]/platform-sections:grid"
      >
        {SECTIONS.map(({ title, tabs }) => (
          <div key={title} role="group" aria-label={title} className="min-w-0 space-y-1.5 p-2.5">
            <p className={cn(chromeText.xs, 'm-0 px-1.5 font-medium text-ink3')}>{title}</p>
            <div className="flex flex-wrap gap-0.5">
              {tabs.map((tab) => (
                <button
                  key={tab.value}
                  type="button"
                  aria-current={tab.value === value ? 'page' : undefined}
                  className={cn(
                    chromeText.xs,
                    focusRing,
                    'min-h-8 rounded-[var(--radius)] px-2 font-medium',
                    tab.value === value ? 'bg-panel2 text-ink' : 'text-ink2 hover:bg-panel2',
                  )}
                  onClick={() => onChange(tab.value)}
                >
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
