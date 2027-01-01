import { Suspense, useId, useMemo, type ReactNode } from 'react';
import type { LucideIcon } from 'lucide-react';
import {
  areBackendCodesEnabled,
  type ModuleHue,
} from '@linearbits/sdk';
import {
  EmptyState,
  tabPanelProps,
  Tabs,
  type PageContainerSize,
  type TabItem,
} from '@linearbits/sdk/ui';
import { useErpBootstrap, useErpCan } from '@erp/hooks/useErpSession';
import { useQueryParam } from '@erp/hooks/useQueryParam';
import { ErpEmbeddedPageProvider, ErpPage } from './ErpPage';
import { ErpLoading } from './ErpLoading';
import { PanelBoundary } from './PanelBoundary';

export interface ErpTabbedItem<Id extends string = string> {
  readonly id: Id;
  readonly label: string;
  readonly icon?: LucideIcon | undefined;
  readonly permission?: string | undefined;
  readonly backendModules?: readonly string[] | undefined;
  readonly count?: number | undefined;
  readonly render: () => ReactNode;
}

/**
 * Consolidates closely related sibling views into one URL-backed tabbed page
 * (`?tab=...`) so sidebar menus stay focused while keeping deep links, Back,
 * permissions, and embedded `<ErpPage>` child screens working cleanly.
 */
export function ErpTabbedPage<Id extends string>({
  title,
  eyebrow,
  description,
  icon,
  hue,
  size = 'large',
  fill = false,
  param = 'tab',
  defaultTab,
  tabsLabel,
  docsHref,
  actions,
  tabs,
}: {
  readonly title: string;
  readonly eyebrow?: string | undefined;
  readonly description?: string | undefined;
  readonly icon?: LucideIcon | undefined;
  readonly hue?: ModuleHue | undefined;
  readonly size?: PageContainerSize | undefined;
  readonly fill?: boolean | undefined;
  readonly param?: string | undefined;
  readonly defaultTab?: Id | undefined;
  readonly tabsLabel?: string | undefined;
  readonly docsHref?: string | null | undefined;
  readonly actions?: ReactNode;
  readonly tabs: readonly ErpTabbedItem<Id>[];
}) {
  const can = useErpCan();
  const enabled = useErpBootstrap().data?.enabledModules;
  const idPrefix = useId();

  const available = useMemo(
    () =>
      tabs.filter(
        (tab) =>
          can(tab.permission) && areBackendCodesEnabled(tab.backendModules, enabled),
      ),
    [tabs, can, enabled],
  );
  const allowedIds = useMemo(() => available.map((tab) => tab.id), [available]);
  const fallbackTab = (
    defaultTab && allowedIds.includes(defaultTab) ? defaultTab : allowedIds[0]
  ) as Id;

  const [rawTab, setTab] = useQueryParam<Id>(param, fallbackTab, {
    allowed: allowedIds.length > 0 ? allowedIds : undefined,
  });
  const active = available.find((tab) => tab.id === rawTab) ?? available[0];

  const tabItems = useMemo<readonly TabItem<Id>[]>(
    () =>
      available.map((tab) => {
        const Icon = tab.icon;
        return {
          id: tab.id,
          label: tab.label,
          ...(Icon ? { icon: <Icon className="size-3.5" aria-hidden="true" /> } : {}),
          ...(tab.count !== undefined ? { count: tab.count } : {}),
        };
      }),
    [available],
  );

  return (
    <ErpPage
      title={title}
      eyebrow={eyebrow}
      description={description}
      icon={icon}
      hue={hue}
      size={size}
      fill={fill}
      docsHref={docsHref}
      actions={actions}
      subHeader={
        available.length > 1 ? (
          <Tabs
            idPrefix={idPrefix}
            aria-label={tabsLabel ?? `${title} views`}
            items={tabItems}
            value={active?.id ?? fallbackTab}
            onChange={(next) => setTab(next, { push: true })}
            className="flex flex-wrap items-center gap-0.5 border-b-0"
          />
        ) : undefined
      }
    >
      {active ? (
        <div
          {...(available.length > 1 ? tabPanelProps(idPrefix, active.id) : {})}
          className={fill ? 'flex min-h-0 min-w-0 flex-1 flex-col overflow-hidden' : 'min-w-0'}
        >
          <PanelBoundary what={active.label} resetKeys={[active.id]}>
            <Suspense fallback={<ErpLoading label={`Loading ${active.label}…`} />}>
              <ErpEmbeddedPageProvider>{active.render()}</ErpEmbeddedPageProvider>
            </Suspense>
          </PanelBoundary>
        </div>
      ) : (
        <EmptyState
          title="No views available"
          hint="Your role does not have access to any tab on this page."
        />
      )}
    </ErpPage>
  );
}
