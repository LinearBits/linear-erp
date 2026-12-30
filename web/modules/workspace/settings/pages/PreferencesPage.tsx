import { useMemo, useRef, useState, type FormEvent } from 'react';
import { Link } from 'react-router-dom';
import { SlidersHorizontalIcon } from 'lucide-react';
import {
  Btn,
  chromeText,
  cn,
  focusRing,
  INPUT_CLS,
  Skeleton,
  TextInput,
  useToast,
} from '@linearbits/sdk/ui';
import { erpRequest } from '@erp-platform/api/client';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import { useErpCompany, useErpSession } from '@erp/hooks/useErpSession';
import {
  ERP_DENSITIES,
  DEFAULT_ERP_PREFS,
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
  DEFAULT_PREFERENCES,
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

const screenChoices = ({
  density,
  contentWidth,
  showLedes,
  showKpis,
  focusMode,
  railFocus,
}: ErpPrefs) => ({ density, contentWidth, showLedes, showKpis, focusMode, railFocus });

function ScreensPanel({ prefs }: { readonly prefs: ErpPrefs }) {
  const [previous, setPrevious] = useState<ReturnType<typeof screenChoices> | null>(null);
  const defaults = screenChoices(DEFAULT_ERP_PREFS);
  const isDefault = JSON.stringify(screenChoices(prefs)) === JSON.stringify(defaults);
  const change = (next: Partial<ReturnType<typeof screenChoices>>) => {
    setPrevious(null);
    updateErpPrefs((p) => ({ ...p, ...next }));
  };
  return (
    <ErpSection
      title="Screens"
      description="Screen changes apply immediately."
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
            onChange={(density) => change({ density })}
          />
        </SettingRow>
        <SettingRow label="Page width">
          <Segments<ErpContentWidth>
            label="Page width"
            options={WIDTH_OPTIONS}
            value={prefs.contentWidth}
            onChange={(contentWidth) => change({ contentWidth })}
          />
        </SettingRow>
        {SCREEN_SWITCHES.map((item) => (
          <ErpSwitch
            className="settings-row"
            key={item.key}
            label={item.label}
            hint={item.hint}
            checked={prefs[item.key]}
            onChange={(on) => change({ [item.key]: on })}
          />
        ))}
      </SettingRows>
      <div className="flex gap-2 px-3 py-2">
        {previous && isDefault ? (
          <Btn variant="quiet" onClick={() => change(previous)}>
            Undo screen reset
          </Btn>
        ) : (
          <Btn
            variant="quiet"
            disabled={isDefault}
            onClick={() => {
              setPrevious(screenChoices(prefs));
              updateErpPrefs((p) => ({ ...p, ...defaults }));
            }}
          >
            Reset screens
          </Btn>
        )}
      </div>
    </ErpSection>
  );
}

function PreferencesForm({
  saved,
  appSettings,
  blocked,
}: {
  readonly saved: DisplayPreferences;
  readonly appSettings: unknown;
  readonly blocked: boolean;
}) {
  const toast = useToast();
  const company = useErpCompany();
  const formRef = useRef<HTMLFormElement>(null);
  const [source, setSource] = useState(saved);
  const [sample, setSample] = useState(String(SAMPLE_AMOUNT));
  const {
    draft: prefs,
    saved: baseline,
    dirty,
    setDraft,
    discard,
    markSaved,
  } = useSettingsDraft(source);
  const [error, setError] = useSaveError(baseline);
  const [saving, setSaving] = useState(false);
  const writing = useRef(false);
  const changed = JSON.stringify(source) !== JSON.stringify(saved);
  if (changed && (!dirty || error) && !saving) setSource(saved);
  const holdFocus = useFocusKeeper(formRef, saving);
  const prompt = useSettingsDraftGuard(dirty);
  const now = useMemo(() => new Date(), []);
  const amount = Number(sample);
  const validAmount = sample.trim() !== '' && Number.isFinite(amount);
  const preview = previewFormats(
    prefs,
    now,
    validAmount ? amount : 0,
    company?.currency,
    company?.timezone,
  );

  const save = async (event: FormEvent) => {
    event.preventDefault();
    if (!dirty || saving || writing.current || blocked || changed) return;
    writing.current = true;
    holdFocus();
    setSaving(true);
    setError(null);
    try {
      await erpRequest('/api/v1/auth/me', {
        method: 'PATCH',
        body: preferencesPatch(prefs, appSettings),
      });
      markSaved(prefs);
      invalidateErpResources('settings:me');
      toast.push('Preferences saved', 'success');
    } catch (err) {
      setError(errorText(err, 'Could not save your preferences.'));
    } finally {
      writing.current = false;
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
          <div className="px-3 py-2">
            <Btn
              type="button"
              variant="quiet"
              disabled={saving || JSON.stringify(prefs) === JSON.stringify(DEFAULT_PREFERENCES)}
              onClick={() => setDraft(() => DEFAULT_PREFERENCES)}
            >
              Use default formats
            </Btn>
          </div>
          {changed && dirty && (
            <ErpFormError className="m-3">
              Your saved formats changed. Discard edits to load the latest preferences.
            </ErpFormError>
          )}
          {error && (
            <div className="px-[var(--erp-panel-pad,0.75rem)] pb-3">
              <ErpFormError>{error}</ErpFormError>
            </div>
          )}
          {dirty && (blocked || changed) ? (
            <Btn
              variant="quiet"
              type="button"
              disabled={saving}
              onClick={() => {
                holdFocus();
                setSource(saved);
                discard();
              }}
            >
              Discard changes
            </Btn>
          ) : (
            <SaveBar
              dirty={dirty}
              saving={saving}
              saveLabel="Save preferences"
              onDiscard={() => {
                holdFocus();
                discard();
              }}
            />
          )}
          {prompt}
        </form>
      </ErpSection>
      <label className="flex flex-wrap items-center gap-2">
        <span className={cn(chromeText.sm, 'text-ink2')}>Preview amount</span>
        <TextInput
          type="number"
          step="any"
          className="max-w-48"
          value={sample}
          onChange={(event) => setSample(event.target.value)}
        />
      </label>
      <KpiRow label="Format preview" live essential>
        <StatTile label="Date" value={preview.date} hint="Today" />
        <StatTile
          label="Date and time"
          value={preview.dateTime}
          hint={company?.timezone ?? 'Browser time'}
        />
        <StatTile label="Number" value={validAmount ? preview.number : '—'} />
        <StatTile
          label="Amount"
          value={validAmount ? preview.money : '—'}
          hint={company?.currency ?? 'No currency'}
        />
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
  const session = useErpSession();
  const accountKey = JSON.stringify([
    session.status === 'ready' ? session.epoch : null,
    me.data?.['id'],
  ]);
  const error = me.lastError || me.error;
  const refused = [401, 403, 404, 410].includes(me.lastErrorStatus ?? me.errorStatus ?? 0);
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
          {error && (!me.data || refused) ? (
            <LoadFailed title="Could not load your preferences" error={error} onRetry={me.reload} />
          ) : !saved ? (
            <ErpStack tight role="status" aria-busy="true" aria-label="Loading preferences">
              <Skeleton className="h-20" />
              <Skeleton className="h-36" />
            </ErpStack>
          ) : (
            <>
              {error && (
                <LoadFailed
                  quiet
                  title="Could not refresh your preferences"
                  error={error}
                  onRetry={me.reload}
                />
              )}
              <PreferencesForm
                key={accountKey}
                saved={saved}
                appSettings={me.data?.['app_settings']}
                blocked={me.loading || Boolean(error)}
              />
            </>
          )}
        </div>
        <SettingCards>
          <ScreensPanel key={accountKey} prefs={prefs} />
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
