import { Link, useParams } from 'react-router-dom';
import { ChevronRightIcon, SlidersHorizontalIcon } from 'lucide-react';
import { chromeText, cn, EmptyState, focusRing } from '@linearbits/sdk/ui';
import { ButtonLink } from '@erp/components/ButtonLink';
import { ErpPage } from '@erp/components/ErpPage';
import { ModuleAutomationPanel } from '@erp/components/ModuleAutomationPanel';
import { ErpSection, ErpStack } from '@erp/components/PageKit';
import { erpModulePath } from '@erp/erpPaths';
import {
  useErpConfiguration,
  type ConfigurationApp,
  type ConfigurationLink,
} from '@erp/hooks/useErpConfiguration';

const APP_CONFIGURATIONS = erpModulePath('settings', 'app');

function LinkRows({ links }: { readonly links: readonly ConfigurationLink[] }) {
  return (
    <ul className="divide-y divide-edge">
      {links.map((link) => (
        <li key={link.href}>
          <Link
            to={link.href}
            className={cn(
              focusRing,
              'flex min-h-12 items-center justify-between gap-4 px-4 py-2 hover:bg-panel2',
            )}
          >
            <span className="min-w-0">
              <span className={cn(chromeText.sm, 'block font-medium text-ink')}>{link.title}</span>
              {link.description && (
                <span className={cn(chromeText.xs, 'mt-0.5 block text-ink3')}>
                  {link.description}
                </span>
              )}
            </span>
            <ChevronRightIcon
              aria-hidden="true"
              className="size-4 shrink-0 text-ink3 rtl:-scale-x-100"
            />
          </Link>
        </li>
      ))}
    </ul>
  );
}

function ApplicationList({ apps }: { readonly apps: readonly ConfigurationApp[] }) {
  const groups = new Map<string, ConfigurationApp[]>();
  for (const app of apps) {
    const group = groups.get(app.category) ?? [];
    group.push(app);
    groups.set(app.category, group);
  }
  return (
    <ErpStack>
      {[...groups].map(([category, group]) => (
        <ErpSection key={category} title={category} collapsible={false}>
          <LinkRows links={group} />
        </ErpSection>
      ))}
    </ErpStack>
  );
}

export default function AppConfigurationPage() {
  const { appId } = useParams<{ appId: string }>();
  const { apps } = useErpConfiguration();
  const app = apps.find((item) => item.id === appId);

  return (
    <ErpPage
      size="small"
      icon={app?.icon ?? SlidersHorizontalIcon}
      title={app ? `${app.title} configuration` : 'App configuration'}
      description={
        appId ? undefined : 'Find company settings and setup records for the apps you can use.'
      }
      actions={
        appId && (
          <ButtonLink to={APP_CONFIGURATIONS} variant="quiet">
            All apps
          </ButtonLink>
        )
      }
    >
      {app ? (
        <ErpStack>
          {app.settings.length > 0 && (
            <ErpSection title="Settings" collapsible={false}>
              <LinkRows links={app.settings} />
            </ErpSection>
          )}
          {app.records.length > 0 && (
            <ErpSection title="Setup records" collapsible={false}>
              <LinkRows links={app.records} />
            </ErpSection>
          )}
          {app.category !== 'Automation' && <ModuleAutomationPanel moduleId={app.id} />}
        </ErpStack>
      ) : appId || !apps.length ? (
        <EmptyState
          icon={<SlidersHorizontalIcon />}
          title={appId ? 'App configuration is unavailable' : 'No app configuration available'}
          hint="Configuration depends on which apps are enabled and what your role can access."
        />
      ) : (
        <ApplicationList apps={apps} />
      )}
    </ErpPage>
  );
}
