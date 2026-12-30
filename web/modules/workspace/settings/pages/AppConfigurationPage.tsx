import { Link, useParams } from 'react-router-dom';
import { ChevronRightIcon, SlidersHorizontalIcon } from 'lucide-react';
import { chromeText, cn, EmptyState, focusRing, INPUT_CLS } from '@linearbits/sdk/ui';
import { SearchField, NoMatches } from '@erp/components/HubParts';
import { useQueryParam, useQueryText } from '@erp/hooks/useQueryParam';
import { normalizeText } from '../lib/settingsSearch';
import { ButtonLink } from '@erp/components/ButtonLink';
import { ErpPage } from '@erp/components/ErpPage';
import { ModuleAutomationPanel } from '@erp/components/ModuleAutomationPanel';
import { ErpSection, ErpStack, ErpToolbar } from '@erp/components/PageKit';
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

function ConfigurationBrowser({
  apps,
  detail,
}: {
  readonly apps: readonly ConfigurationApp[];
  readonly detail: boolean;
}) {
  const [query, setQuery] = useQueryText('q');
  const [category, setCategory] = useQueryParam('category', '');
  const [typeFilter, setKind] = useQueryParam('kind', '');
  const kind = typeFilter === 'Settings' || typeFilter === 'Setup records' ? typeFilter : '';
  const categories = [...new Set(apps.map((app) => app.category))];
  const selected = detail ? undefined : categories.find((item) => item === category);
  const terms = normalizeText(query).split(' ').filter(Boolean);
  const matches = (...parts: (string | undefined)[]) => {
    const text = normalizeText(parts.join(' '));
    return terms.every((term) => text.includes(term));
  };
  const groups = new Map<string, ConfigurationLink[]>();
  const add = (title: string, link: ConfigurationLink) => {
    const group = groups.get(title) ?? [];
    if (!group.some((item) => item.href === link.href)) group.push(link);
    groups.set(title, group);
  };
  for (const app of apps) {
    if (selected && selected !== app.category) continue;
    if (!detail && !kind && matches(app.title, app.category)) {
      add(app.category, app);
      continue;
    }
    for (const [type, links] of [
      ['Settings', app.settings],
      ['Setup records', app.records],
    ] as const) {
      if (kind && kind !== type) continue;
      for (const link of links) {
        if (!matches(app.title, link.title, link.description)) continue;
        add(detail ? type : app.title, link);
      }
    }
  }
  return (
    <ErpStack>
      <ErpToolbar
        label="Find app configuration"
        start={
          <SearchField
            label="Search configuration"
            placeholder="Search apps and setup…"
            value={query}
            onChange={setQuery}
            slashFocus
          />
        }
        end={
          <>
            {!detail && categories.length > 1 && (
              <select
                aria-label="App category"
                className={cn(INPUT_CLS, 'erp-select')}
                value={selected ?? ''}
                onChange={(event) => setCategory(event.target.value || null)}
              >
                <option value="">All categories</option>
                {categories.map((item) => (
                  <option key={item} value={item}>
                    {item}
                  </option>
                ))}
              </select>
            )}
            <select
              aria-label="Configuration type"
              className={cn(INPUT_CLS, 'erp-select')}
              value={kind}
              onChange={(event) => setKind(event.target.value || null)}
            >
              <option value="">All types</option>
              <option>Settings</option>
              <option>Setup records</option>
            </select>
          </>
        }
      />
      {!groups.size && (query || kind || selected) && (
        <NoMatches
          title="No matching configuration"
          hint="Try a different app or setup name."
          onClear={() => {
            setQuery('');
            setKind(null, { resets: ['category'] });
          }}
          clearLabel="Clear filters"
        />
      )}
      {[...groups].map(([title, links]) => (
        <ErpSection key={title} title={title} count={links.length} collapsible={false}>
          <LinkRows links={links} />
        </ErpSection>
      ))}
    </ErpStack>
  );
}

export default function AppConfigurationPage() {
  const { appId } = useParams<{ appId: string }>();
  const { apps: configuration, canOpen } = useErpConfiguration();
  const visible = (link: ConfigurationLink) => canOpen?.(link.href) !== false;
  const apps: ConfigurationApp[] = configuration.filter(visible).map((app) => ({
    ...app,
    settings: app.settings.filter(visible),
    records: app.records.filter(visible),
  }));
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
          {(app.settings.length > 0 || app.records.length > 0) && (
            <ConfigurationBrowser apps={[app]} detail />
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
        <ConfigurationBrowser apps={apps} detail={false} />
      )}
    </ErpPage>
  );
}
