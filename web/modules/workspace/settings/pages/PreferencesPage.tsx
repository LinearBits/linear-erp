import { useMemo, useRef, useState, type FormEvent } from 'react';
import { Link } from 'react-router-dom';
import { SlidersHorizontalIcon } from 'lucide-react';
import { chromeText, cn, focusRing, INPUT_CLS, Skeleton, useToast } from '@linearbits/sdk/ui';
import { erpRequest } from '@erp-platform/api/client';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import { useErpCompany } from '@erp/hooks/useErpSession';
import {
  ERP_DENSITIES,
  ERP_DENSITY_LABEL,
  updateErpPrefs,
  useErpPrefs,
  type ErpContentWidth,
  type ErpDensity,
  type ErpPrefs,
} from '@erp/hooks/useErpPrefs';
import { ErpFormError } from '@erp/components/ErpFormError';
import { ErpPage } from '@erp/components/ErpPage';
import { KpiRow, LoadFailed } from '@erp/components/HubParts';
import { ErpSection, ErpStack, ErpSwitch } from '@erp/components/PageKit';
import { RefreshButton } from '@erp/components/RefreshButton';
import { Segments } from '@erp/components/Segments';
import { StatTile } from '@erp/components/charts/StatParts';
import {
  CURRENCY_DISPLAYS,
  DATE_STYLES,
  LOCALE_OPTIONS,
  preferencesPatch,
  previewFormats,
  readPreferences,
  type DisplayPreferences,
} from '../lib/preferences';
import { companyProfilePath, errorText } from '../lib/common';
import { SettingsSectionNav } from '../components/BusinessSettingsLayout';
import { SettingCards, SettingRow, SettingRows } from '../components/SettingRows';
import { FactRow, SaveBar } from '../components/SettingsParts';
import { useMe } from '../lib/data';
import { useSettingFocus } from '../components/useSettingFocus';
import { useSettingsDraftGuard } from '../components/useSettingsDraftGuard';
import { useFocusKeeper, useSaveError, useSettingsDraft } from '../components/settingsForm';

const SAMPLE_AMOUNT = 1234567.89;
const SECTIONS = [
  { id: 'display-formats', label: 'Language and formats' },
  { id: 'screen-preferences', label: 'Screens' },
  { id: 'company-defaults', label: 'Company defaults' },
] as const;

const DENSITY_OPTIONS = ERP_DENSITIES.map((value) => ({ value, label: ERP_DENSITY_LABEL[value] }));
const WIDTH_OPTIONS = [
  { value: 'full', label: 'Full width' },
  { value: 'contained', label: 'Centered' },
] as const satisfies readonly { value: ErpContentWidth; label: string }[];

type ScreenSwitch = 'showLedes' | 'showKpis' | 'focusMode' | 'railFocus';

const SCREEN_SWITCHES: readonly {
  readonly key: ScreenSwitch;
  readonly label: string;
  readonly hint: string;
}[] = [
  { key: 'showLedes', label: 'Page descriptions', hint: 'The line under each page title.' },
  { key: 'showKpis', label: 'Summary tiles', hint: 'The figures at the top of hubs and reports.' },
  {
    key: 'focusMode',
    label: 'Focus mode',
    hint: 'The navigation rail steps aside on ERP screens.',
  },
  {
    key: 'railFocus',
    label: 'Sidebar shows the open app',
    hint: 'Inside an app, other apps fold under "Other apps". Search still finds every screen.',
  },
];

function ScreensPanel({ prefs }: { readonly prefs: ErpPrefs }) {
  const flip = (key: ScreenSwitch, on: boolean) => updateErpPrefs((p) => ({ ...p, [key]: on }));
  return (
    <ErpSection
      title="Screens"
      description="Applies at once, in this browser."
      domId="screen-preferences"
      className="scroll-mt-6"
      landmark
    >
      <SettingRows>
        <SettingRow label="Density">
          <Segments<ErpDensity>
            label="Density"
            options={DENSITY_OPTIONS}
            value={prefs.density}
            onChange={(density) => updateErpPrefs((p) => ({ ...p, density }))}
          />
        </SettingRow>
        <SettingRow label="Page width">
          <Segments<ErpContentWidth>
            label="Page width"
            options={WIDTH_OPTIONS}
            value={prefs.contentWidth}
            onChange={(contentWidth) => updateErpPrefs((p) => ({ ...p, contentWidth }))}
          />
        </SettingRow>
        {SCREEN_SWITCHES.map((item) => (
          <ErpSwitch
            className="settings-row"
            key={item.key}
            label={item.label}
            hint={item.hint}
            checked={prefs[item.key]}
            onChange={(on) => flip(item.key, on)}
          />
        ))}
      </SettingRows>
    </ErpSection>
  );
}

function PreferencesForm({ saved }: { readonly saved: DisplayPreferences }) {
  const toast = useToast();
  const company = useErpCompany();
  const formRef = useRef<HTMLFormElement>(null);
  const {
    draft: prefs,
    saved: baseline,
    dirty,
    setDraft,
    discard,
    markSaved,
  } = useSettingsDraft(saved);
  const [error, setError] = useSaveError(baseline);
  const [saving, setSaving] = useState(false);
  const holdFocus = useFocusKeeper(formRef, saving);
  const prompt = useSettingsDraftGuard(dirty);
  const now = useMemo(() => new Date(), []);
  const preview = previewFormats(prefs, now, SAMPLE_AMOUNT, company?.currency, company?.timezone);

  const save = async (event: FormEvent) => {
    event.preventDefault();
    if (!dirty || saving) return;
    holdFocus();
    setSaving(true);
    setError(null);
    try {
      await erpRequest('/api/v1/auth/me', { method: 'PATCH', body: preferencesPatch(prefs) });
      markSaved(prefs);
      invalidateErpResources('settings:me');
      toast.push('Preferences saved', 'success');
    } catch (err) {
      setError(errorText(err, 'Could not save your preferences.'));
    } finally {
      setSaving(false);
    }
  };

  return (
    <SettingCards>
      <ErpSection
        title="Language and formats"
        description="Saved with your ERP account and applied on every device."
        domId="display-formats"
        className="scroll-mt-6"
      >
        <form
          ref={formRef}
          tabIndex={-1}
          aria-label="Language and formats"
          onSubmit={(e) => void save(e)}
          className="outline-none"
        >
          <SettingRows>
            <SettingRow label="Language and region" hint="How dates and numbers are written.">
              {(id) => (
                <select
                  id={id}
                  className={cn(INPUT_CLS, 'erp-select')}
                  value={prefs.locale}
                  disabled={saving}
                  onChange={(e) => setDraft((p) => ({ ...p, locale: e.target.value }))}
                >
                  {LOCALE_OPTIONS.map((o) => (
                    <option key={o.value || 'browser'} value={o.value}>
                      {o.label}
                    </option>
                  ))}
                </select>
              )}
            </SettingRow>
            <SettingRow label="Dates">
              <Segments
                label="Date style"
                options={DATE_STYLES}
                value={prefs.dateStyle}
                disabled={saving}
                onChange={(dateStyle) => setDraft((p) => ({ ...p, dateStyle }))}
              />
            </SettingRow>
            <SettingRow label="Currencies show as">
              <Segments
                label="Currency display"
                options={CURRENCY_DISPLAYS}
                value={prefs.currencyDisplay}
                disabled={saving}
                onChange={(currencyDisplay) => setDraft((p) => ({ ...p, currencyDisplay }))}
              />
            </SettingRow>
          </SettingRows>
          {error && (
            <div className="px-[var(--erp-panel-pad,0.75rem)] pb-3">
              <ErpFormError>{error}</ErpFormError>
            </div>
          )}
          <SaveBar
            dirty={dirty}
            saving={saving}
            saveLabel="Save preferences"
            onDiscard={() => {
              holdFocus();
              discard();
            }}
          />
          {prompt}
        </form>
      </ErpSection>
      <KpiRow label="Format preview" live essential>
        <StatTile label="Date" value={preview.date} hint="Today" />
        <StatTile
          label="Date and time"
          value={preview.dateTime}
          hint={company?.timezone ?? 'Browser time'}
        />
        <StatTile label="Number" value={preview.number} />
        <StatTile label="Amount" value={preview.money} hint={company?.currency ?? 'No currency'} />
      </KpiRow>
    </SettingCards>
  );
}

/**
 * Settings → Preferences (`/erp/settings/preferences`): the viewer's own
 * language, date and currency formats (kept with their ERP account) and how
 * ERP screens are laid out (density, width, descriptions, summary tiles, the
 * slim header and focus mode; the same choices as each page's view options).
 */
export default function PreferencesPage() {
  useSettingFocus();
  const company = useErpCompany();
  const prefs = useErpPrefs();
  const me = useMe();
  const saved = useMemo(
    () => (me.data ? readPreferences(me.data['app_settings']) : null),
    [me.data],
  );

  return (
    <ErpPage
      size="default"
      icon={SlidersHorizontalIcon}
      eyebrow="Settings"
      title="Preferences"
      description="Your language, date and currency formats, and how dense screens are. Only you see these."
      actions={<RefreshButton loading={me.loading} onClick={me.reload} />}
    >
      <ErpStack>
        <SettingsSectionNav sections={SECTIONS} />
        <div id={saved ? undefined : 'display-formats'} className="scroll-mt-6">
          {me.error && !me.data ? (
            <LoadFailed
              title="Could not load your preferences"
              error={me.error}
              onRetry={me.reload}
            />
          ) : !saved ? (
            <ErpStack tight role="status" aria-busy="true" aria-label="Loading preferences">
              <Skeleton className="h-20" />
              <Skeleton className="h-36" />
            </ErpStack>
          ) : (
            <PreferencesForm saved={saved} />
          )}
        </div>
        <SettingCards>
          <ScreensPanel prefs={prefs} />
          <ErpSection title="Company defaults" domId="company-defaults" className="scroll-mt-6">
            <dl className="m-0 divide-y divide-edge px-[var(--erp-panel-pad,0.75rem)] py-1">
              <FactRow label="Company" value={company?.name ?? '—'} />
              <FactRow label="Books kept in" value={company?.currency ?? '—'} />
              <FactRow label="Time zone" value={company?.timezone ?? '—'} />
            </dl>
            <div className="border-t border-edge px-[var(--erp-panel-pad,0.75rem)] py-2">
              <Link
                to={companyProfilePath(company?.id)}
                className={cn(
                  chromeText.xs,
                  focusRing,
                  'font-medium text-[var(--eh-ink)] underline',
                )}
              >
                Open the company profile
              </Link>
            </div>
          </ErpSection>
        </SettingCards>
      </ErpStack>
    </ErpPage>
  );
}
