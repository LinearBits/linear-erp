import { useMemo, useState } from 'react';
import { useNavigate, useParams } from 'react-router-dom';
import { SlidersHorizontal } from 'lucide-react';
import { chromeText, cn } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import { ErpPage } from '@erp/components/ErpPage';
import { ErpStack, ErpToolbar } from '@erp/components/PageKit';
import { RefreshButton } from '@erp/components/RefreshButton';
import { Segments } from '@erp/components/Segments';
import { useUnsavedChanges } from '@erp/components/UnsavedChanges';
import { MODULE_SETTINGS, findModuleSettings } from '../lib/settingsSchema';
import { useModuleSettingsRows, useModulesOn } from '../data';
import { SchemaSettingsForm } from '../components/SchemaSettingsForm';
import { AppOffState } from '../components/SettingsParts';
import { useSettingFocus } from '../components/useSettingFocus';

/**
 * Settings → Module settings (`/erp/settings/configure/:moduleCode`): each
 * enabled module's company settings as a typed form, saved with
 * `saveModuleSettings` (the module's configure permission, or settings
 * edit). Switching to another app's settings asks before it drops unsaved
 * edits. Stock, purchasing and till rules live on the Inventory and POS
 * settings pages.
 */
export default function ModuleConfigPage() {
  useSettingFocus();
  const { moduleCode = '' } = useParams<{ moduleCode: string }>();
  const navigate = useNavigate();
  const has = useModulesOn();
  const available = useMemo(() => MODULE_SETTINGS.filter((s) => has(s.backendModules)), [has]);
  const requested = moduleCode ? findModuleSettings(moduleCode) : undefined;
  const schema =
    (requested && available.includes(requested) ? requested : undefined) ?? available[0];
  const unknown = moduleCode !== '' && !requested;
  const rows = useModuleSettingsRows(schema?.category ?? null);
  const [dirty, setDirty] = useState(false);
  const { guard, prompt } = useUnsavedChanges(dirty, {
    body: 'The changes to these settings have not been saved.',
  });

  return (
    <ErpPage
      icon={SlidersHorizontal}
      eyebrow="Settings"
      title={schema ? `${schema.title} settings` : 'Module settings'}
      description={
        schema?.description ??
        'Company settings for each app: terms, numbering, approvals and more.'
      }
      actions={
        schema && (
          <RefreshButton
            loading={rows.loading}
            onClick={() => invalidateErpResources(`settings:rules:${schema.category}`)}
          />
        )
      }
    >
      {!schema ? (
        <AppOffState
          icon={<SlidersHorizontal />}
          title="No module settings to show"
          hint="Turn on Sales, HR, Payroll, Reports, Tax or Workflows in Apps to set their rules here."
        />
      ) : (
        <ErpStack>
          {unknown && (
            <p className={cn(chromeText.sm, 'text-warn')} role="status">
              {`“${moduleCode}” has no settings here. Showing ${schema.title}.`}
            </p>
          )}
          {available.length > 1 && (
            <ErpToolbar
              label="Choose an app"
              sticky
              start={
                <Segments
                  label="Settings for"
                  options={available.map((s) => ({ value: s.category, label: s.title }))}
                  value={schema.category}
                  onChange={(next) =>
                    guard(() => void navigate(erpModulePath('settings', `configure/${next}`)))
                  }
                />
              }
            />
          )}
          <SchemaSettingsForm key={schema.category} schema={schema} onDirtyChange={setDirty} />
        </ErpStack>
      )}
      {prompt}
    </ErpPage>
  );
}
