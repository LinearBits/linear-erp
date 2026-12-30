import { useState } from 'react';
import { useNavigate, useParams } from 'react-router-dom';
import { Building2Icon, LockIcon, SlidersHorizontalIcon } from 'lucide-react';
import { EmptyState } from '@linearbits/sdk/ui';
import { NoMatches } from '@erp/components/HubParts';
import {
  SettingsResults,
  SettingsSearchField,
  useSettingsSearch,
  useVisibleSettings,
} from '../components/SettingsFinder';
import { erpModulePath } from '@erp/erpPaths';
import { useErpCan, useErpCompanyId } from '@erp/hooks/useErpSession';
import { useSettingsNavigationGuard } from '@erp/hooks/useErpConfiguration';
import { canReadModuleSettings } from '@erp/kit/settingsPermissions';
import { ButtonLink } from '@erp/components/ButtonLink';
import { ErpPage } from '@erp/components/ErpPage';
import { ModuleAutomationPanel } from '@erp/components/ModuleAutomationPanel';
import { ErpStack, ErpToolbar } from '@erp/components/PageKit';
import { RefreshButton } from '@erp/components/RefreshButton';
import { Segments } from '@erp/components/Segments';
import { useUnsavedChanges } from '@erp/components/UnsavedChanges';
import {
  MODULE_SETTINGS,
  findModuleSettings,
  type ModuleSettingsSchema,
} from '../lib/settingsSchema';
import { useModuleSettingsRows, useModulesOn } from '../lib/data';
import { SchemaSettingsForm } from '../components/SchemaSettingsForm';
import { AppOffState, SettingsLinkList } from '../components/SettingsParts';
import { useSettingFocus } from '../components/useSettingFocus';

/** The app whose rules and workflows go with a category of settings; reports and workflows have none. */
const APP_OF: Readonly<Record<string, string>> = {
  bookings: 'bookings',
  collections: 'finance',
  hr: 'hr',
  memberships: 'memberships',
  payroll: 'payroll',
  sales: 'sales',
  tax: 'tax',
};

const configurationPath = (category?: string) =>
  erpModulePath('settings', category ? `configure/${category}` : 'configure');

export default function ModuleConfigPage() {
  useSettingFocus();
  const { moduleCode } = useParams<{ moduleCode: string }>();
  const companyId = useErpCompanyId();
  const can = useErpCan();
  const has = useModulesOn();
  const available = MODULE_SETTINGS.filter(
    (schema) => has(schema.backendModules) && canReadModuleSettings(schema.category, can),
  );
  const requested = moduleCode ? findModuleSettings(moduleCode) : undefined;
  if (companyId && requested && available.includes(requested)) {
    return (
      <ModuleSettingsEditor
        key={`${companyId}:${requested.category}`}
        schema={requested}
        available={available}
      />
    );
  }

  return (
    <ErpPage
      size="small"
      icon={SlidersHorizontalIcon}
      eyebrow="Settings"
      title={requested ? `${requested.title} settings` : 'Module settings'}
    >
      {!companyId ? (
        <EmptyState
          icon={<Building2Icon />}
          title="Choose a company"
          hint="Module settings apply to the company selected in your workspace."
        />
      ) : moduleCode && !requested ? (
        <EmptyState
          icon={<SlidersHorizontalIcon />}
          title="Module settings not found"
          action={<ButtonLink to={configurationPath()}>Browse module settings</ButtonLink>}
        />
      ) : requested && !canReadModuleSettings(requested.category, can) ? (
        <EmptyState
          icon={<LockIcon />}
          title="You don't have access to these settings"
          hint="Ask a workspace administrator for access to this configuration."
          action={<ButtonLink to={configurationPath()}>Browse module settings</ButtonLink>}
        />
      ) : requested ? (
        <AppOffState
          icon={<SlidersHorizontalIcon />}
          title={`${requested.title} is disabled`}
          hint="Enable this app in your workspace to configure it."
        />
      ) : available.length ? (
        <ModuleDirectory available={available} />
      ) : (
        <AppOffState
          icon={<SlidersHorizontalIcon />}
          title="No module settings available"
          hint="Available settings depend on the apps in your workspace and your role."
        />
      )}
    </ErpPage>
  );
}

function ModuleDirectory({ available }: { readonly available: readonly ModuleSettingsSchema[] }) {
  const entries = useVisibleSettings().filter((entry) =>
    available.some((schema) => entry.to === configurationPath(schema.category)),
  );
  const search = useSettingsSearch(entries);
  const { query, finder } = search;
  return (
    <ErpStack>
      <SettingsSearchField
        search={search}
        label="Search module settings"
        placeholder="Search settings across modules…"
      />
      {!query.trim() ? (
        <SettingsLinkList
          label="Module settings"
          links={available.map((schema) => ({
            to: configurationPath(schema.category),
            label: schema.title,
            description: schema.description,
            icon: SlidersHorizontalIcon,
          }))}
        />
      ) : finder.results.length ? (
        <SettingsResults finder={finder} query={query} />
      ) : (
        <NoMatches
          title="No matching module settings"
          hint="Try a module or setting name."
          onClear={search.clear}
          clearLabel="Clear search"
        />
      )}
    </ErpStack>
  );
}

function ModuleSettingsEditor({
  schema,
  available,
}: {
  readonly schema: ModuleSettingsSchema;
  readonly available: readonly ModuleSettingsSchema[];
}) {
  const navigate = useNavigate();
  const rows = useModuleSettingsRows(schema.category);
  const [dirty, setDirty] = useState(false);
  const [saving, setSaving] = useState(false);
  const [refreshRevision, setRefreshRevision] = useState(0);
  const { guard, prompt } = useUnsavedChanges(dirty, {
    body: 'The changes to these settings have not been saved.',
  });
  useSettingsNavigationGuard(dirty ? guard : undefined);
  const app = APP_OF[schema.category];

  return (
    <ErpPage
      size="small"
      icon={SlidersHorizontalIcon}
      eyebrow="Settings"
      title={`${schema.title} settings`}
      description={schema.description}
      actions={
        rows.data !== undefined &&
        !saving && (
          <RefreshButton
            loading={rows.loading}
            onClick={() =>
              guard(() => {
                setRefreshRevision((current) => current + 1);
                rows.reload();
              })
            }
          />
        )
      }
    >
      <ErpStack>
        {available.length > 1 && !saving && (
          <ErpToolbar
            label="Choose an app"
            start={
              <Segments
                label="Settings for"
                options={available.map((s) => ({ value: s.category, label: s.title }))}
                value={schema.category}
                onChange={(next) => {
                  if (next !== schema.category) guard(() => void navigate(configurationPath(next)));
                }}
              />
            }
          />
        )}
        <SchemaSettingsForm
          key={refreshRevision}
          schema={schema}
          withSectionNavigation
          onDirtyChange={setDirty}
          onSavingChange={setSaving}
        />
        {app && <ModuleAutomationPanel moduleId={app} />}
      </ErpStack>
      {prompt}
    </ErpPage>
  );
}
