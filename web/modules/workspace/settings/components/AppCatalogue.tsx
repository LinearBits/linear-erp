import type { ReactNode } from 'react';
import { PuzzleIcon } from 'lucide-react';
import { hueForCategory, PLATFORM_CATEGORIES } from '@linearbits/sdk';
import { Chip, chromeText, cn } from '@linearbits/sdk/ui';
import { AppCardArt } from '@erp/components/AppCardArt';
import { useErpConfiguration } from '@erp/hooks/useErpConfiguration';
import type { TenantApp } from '../lib/apps';

function AppBadges({ app }: { readonly app: TenantApp }) {
  const outsidePlan = app.role === 'optional' && !app.canEnable;
  if (!app.beta && app.role !== 'essential' && !outsidePlan) return null;
  return (
    <span className="erp-app-card__badges inline-flex flex-wrap gap-1.5">
      {app.beta && (
        <Chip tone="accent" icon={null}>
          Beta
        </Chip>
      )}
      {app.role === 'essential' && (
        <Chip tone="muted" icon={null}>
          Built in
        </Chip>
      )}
      {outsidePlan && (
        <Chip tone="warn" icon={null}>
          {app.enabled ? 'Cannot reactivate on this plan' : 'Outside plan'}
        </Chip>
      )}
    </span>
  );
}

export function AppCatalogue({
  title,
  apps,
  layout,
  actions,
}: {
  readonly title: string;
  readonly apps: readonly TenantApp[];
  readonly layout: 'grid' | 'list';
  readonly actions: (app: TenantApp) => ReactNode;
}) {
  const { appPresentation } = useErpConfiguration();
  if (layout === 'list') {
    return (
      <ul aria-label={title} className="m-0 list-none divide-y divide-edge p-0">
        {apps.map((app) => (
          <li
            key={app.id}
            className="flex min-w-0 flex-col gap-2.5 p-[var(--erp-panel-pad,0.75rem)] sm:flex-row sm:items-center sm:justify-between"
          >
            <div className="min-w-0 flex-1 space-y-1">
              <h3
                className={cn(
                  chromeText.sm,
                  'flex flex-wrap items-center gap-2 font-medium text-ink',
                )}
              >
                <span className="wrap-anywhere">{app.title}</span>
                <AppBadges app={app} />
              </h3>
              {app.description && (
                <p className={cn(chromeText.xs, 'wrap-anywhere text-ink3')}>{app.description}</p>
              )}
            </div>
            {actions(app)}
          </li>
        ))}
      </ul>
    );
  }

  const cards = apps.map((app) => ({ app, presentation: appPresentation?.(app.id) }));
  return (
    <ul aria-label={title} className="erp-app-groups">
      {[...PLATFORM_CATEGORIES, 'Other' as const].map((category) => {
        const group = cards.filter(
          ({ presentation }) => (presentation?.category ?? 'Other') === category,
        );
        if (!group.length) return null;
        return (
          <li
            key={category}
            className="erp-app-group"
            data-erp-hue={category === 'Other' ? 'slate' : hueForCategory(category)}
            data-count={group.length}
          >
            <h3 className="erp-app-group__title">{category}</h3>
            <ul aria-label={category} className="erp-app-deck">
              {group.map(({ app, presentation }) => (
                <li className="erp-app-card" key={app.id}>
                  <AppCardArt
                    appId={app.id}
                    moduleId={presentation?.id}
                    icon={presentation?.icon ?? PuzzleIcon}
                  />
                  <div className="erp-app-card__body">
                    <h4 className="erp-app-card__title">{app.title}</h4>
                    <AppBadges app={app} />
                    {app.description && (
                      <p className="erp-app-card__description line-clamp-3" title={app.description}>
                        {app.description}
                      </p>
                    )}
                    {actions(app)}
                  </div>
                </li>
              ))}
            </ul>
          </li>
        );
      })}
    </ul>
  );
}
