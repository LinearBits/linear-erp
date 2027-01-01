import { useCallback, useEffect, useId, useMemo, useRef, useState, type FormEvent } from 'react';
import { Building2Icon, PlusIcon } from 'lucide-react';
import {
  Btn,
  DialogShortcutHint,
  DialogStepFooter,
  DialogStepTabs,
  DialogTemplateRail,
  dialogTabPanelProps,
  Field,
  FormProgressPill,
  PillChoiceGroup,
  SheetSection,
  SheetSeparator,
  SidePanel,
  TextInput,
  chromeText,
  cn,
  useDialogTabs,
  type QuickFillOption,
} from '@linearbits/sdk/ui';
import {
  buildWorkspaceStepTabs,
  CreateWorkspaceRegionSection,
} from './CreateWorkspaceRegionSection';
import { BUSINESS_COUNTRIES, countryHere } from '@erp-platform/businessCountries';
import { invalidateErpResources, useErpResource } from '@erp-platform/api/useErpResource';
import type { ErpWorkspaceSelection } from '@erp-platform/api/session';
import { ErpFormError } from '@erp/components/ErpFormError';
import { provisionErpWorkspace } from '@erp/platform/bridgeApi';
import { checkTenantHostAvailability } from '@erp/platform/publicApi';
import { buildWorkspaceSubdomainUrl } from '@erp/platform/workspaceSubdomain';
import {
  INDUSTRY_PRESETS,
  QUICK_COUNTRY_NAMES,
  WorkspacePreviewCard,
  WorkspaceSubdomainField,
  hostRefusalMessage,
  matchBusinessCountry,
  slugifyWorkspaceHost,
} from './CreateWorkspacePreview';
import {
  CreateWorkspaceModulesSection,
  sendInitialWorkspaceInvites,
  starterModulesForIndustry,
  type InitialTeamInvite,
} from './CreateWorkspaceModulesSection';

/**
 * Slide-over dialog sheet for provisioning a new company ERP workspace.
 * Combines a live workspace preview card, debounced subdomain availability checks,
 * industry starter presets, and automatic country accounting/tax defaults.
 */
export function CreateWorkspaceSheet({
  open,
  onClose,
  baseDomain,
  ownedCount,
  maxOwned,
  onCreated,
}: {
  readonly open: boolean;
  readonly onClose: () => void;
  readonly baseDomain?: string | undefined;
  readonly ownedCount?: number | undefined;
  readonly maxOwned?: number | undefined;
  readonly onCreated: (selection: ErpWorkspaceSelection) => void;
}) {
  const formId = useId();
  const storeNameRef = useRef<HTMLInputElement>(null);
  const hostRef = useRef<HTMLInputElement>(null);
  const countryRef = useRef<HTMLInputElement>(null);
  const submittingRef = useRef(false);

  const [storeName, setStoreName] = useState('');
  const [host, setHost] = useState<string | null>(null);
  const [industry, setIndustry] = useState('');
  const [country, setCountry] = useState('');
  const [currency, setCurrency] = useState('');
  const [timezone, setTimezone] = useState('');
  const [selectedModules, setSelectedModules] = useState<string[]>([]);
  const [modulesCustomized, setModulesCustomized] = useState(false);
  const [invites, setInvites] = useState<readonly InitialTeamInvite[]>([]);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [confirmCancel, setConfirmCancel] = useState(false);
  const [debouncedAddress, setDebouncedAddress] = useState('');
  const tabIds = useMemo(() => ['identity', 'region', 'team'] as const, []);
  const tabs = useDialogTabs(tabIds, { resetKey: open });

  const resetForm = useCallback(() => {
    setStoreName('');
    setHost(null);
    setIndustry('');
    setCountry('');
    setCurrency('');
    setTimezone('');
    setSelectedModules([]);
    setModulesCustomized(false);
    setInvites([]);
    setError(null);
    setConfirmCancel(false);
    setDebouncedAddress('');
  }, []);

  const selectIndustryPreset = useCallback((nextIndustry: string) => {
    setIndustry(nextIndustry);
    setSelectedModules(starterModulesForIndustry(nextIndustry));
    setModulesCustomized(false);
    setConfirmCancel(false);
  }, []);

  const toggleStarterModule = useCallback((moduleId: string) => {
    setSelectedModules((prev) =>
      prev.includes(moduleId) ? prev.filter((id) => id !== moduleId) : [...prev, moduleId],
    );
    setModulesCustomized(true);
    setConfirmCancel(false);
  }, []);

  useEffect(() => {
    if (!open) resetForm();
  }, [open, resetForm]);

  const slug = host ?? slugifyWorkspaceHost(storeName);
  const address = slug.replace(/^-+|-+$/g, '');
  const hostEdited = host !== null;
  const hostValidFormat = address.length >= 3 && /^[a-z0-9-]+$/.test(address);
  const hostInvalid = Boolean(slug) && !hostValidFormat;

  useEffect(() => {
    if (!open || !hostValidFormat) {
      setDebouncedAddress('');
      return;
    }
    const timer = window.setTimeout(() => setDebouncedAddress(address), 300);
    return () => window.clearTimeout(timer);
  }, [open, hostValidFormat, address]);

  const hostCheckKey =
    open && debouncedAddress && debouncedAddress === address
      ? `pad:host-check:${debouncedAddress}`
      : null;
  const hostRead = useErpResource(hostCheckKey, (signal) =>
    checkTenantHostAvailability(debouncedAddress, signal),
  );

  const checkingHost = Boolean(hostCheckKey) && hostRead.loading && hostRead.data === undefined;
  const hostUnavailable =
    Boolean(hostCheckKey) && hostRead.data !== undefined && !hostRead.data.available;
  const hostVerified =
    Boolean(hostCheckKey) && hostRead.data !== undefined && Boolean(hostRead.data.available);
  const hostState: 'idle' | 'checking' | 'available' | 'unavailable' = checkingHost
    ? 'checking'
    : hostUnavailable
      ? 'unavailable'
      : hostVerified
        ? 'available'
        : 'idle';

  const matchedCountry = useMemo(() => matchBusinessCountry(country), [country]);
  const currencyTrimmed = currency.trim().toUpperCase();
  const currencyInvalid = Boolean(currencyTrimmed) && !/^[A-Z]{3}$/.test(currencyTrimmed);
  const resolvedCurrency = currencyTrimmed || matchedCountry?.currency || 'USD';
  const resolvedTimezone = timezone.trim() || matchedCountry?.timeZone || 'UTC';
  const resolvedTaxLabel = matchedCountry
    ? matchedCountry.taxRate > 0
      ? `${matchedCountry.taxRate}% standard`
      : 'No default tax'
    : 'Standard';
  const selectedPreset = useMemo(
    () => INDUSTRY_PRESETS.find((item) => item.id === industry),
    [industry],
  );

  const quickCountries = useMemo<readonly QuickFillOption[]>(() => {
    const detected = countryHere();
    const ordered = detected
      ? [detected, ...QUICK_COUNTRY_NAMES.filter((name) => name !== detected)]
      : [...QUICK_COUNTRY_NAMES];
    return ordered.slice(0, 6).map((name) => {
      const info = BUSINESS_COUNTRIES.find((c) => c.name === name);
      return {
        label: name,
        value: name,
        title: info ? `${info.currency} · ${info.timeZone}` : undefined,
      };
    });
  }, []);

  const fallbackDomain = baseDomain?.trim() || 'linearbits.com';
  const sampleSlug = hostValidFormat ? address : 'your-company';
  const previewUrl = buildWorkspaceSubdomainUrl(sampleSlug, '/', { baseDomain });
  const resolvedHost = previewUrl
    ? previewUrl.replace(/^https?:\/\//, '').replace(/\/+$/, '')
    : `${sampleSlug}.${fallbackDomain}`;
  const previewHost = hostValidFormat
    ? resolvedHost
    : `${address || 'your-company'}${resolvedHost.slice(sampleSlug.length)}`;
  const domainSuffix = resolvedHost.slice(sampleSlug.length) || `.${fallbackDomain}`;

  const dirty =
    open &&
    (Boolean(storeName.trim()) ||
      hostEdited ||
      Boolean(industry) ||
      modulesCustomized ||
      invites.length > 0 ||
      Boolean(country.trim()) ||
      Boolean(currency.trim()) ||
      Boolean(timezone.trim()));

  const completedRequired = [
    Boolean(storeName.trim()),
    hostValidFormat && !hostUnavailable,
    Boolean(country.trim()),
  ].filter(Boolean).length;

  const nextMissing = !storeName.trim()
    ? { label: 'Business name', ref: storeNameRef, tab: 'identity' as const }
    : !hostValidFormat || hostUnavailable
      ? { label: 'Subdomain', ref: hostRef, tab: 'identity' as const }
      : !country.trim()
        ? { label: 'Country', ref: countryRef, tab: 'region' as const }
        : undefined;

  const canSubmit =
    !busy &&
    Boolean(storeName.trim()) &&
    hostValidFormat &&
    !hostUnavailable &&
    Boolean(country.trim()) &&
    !currencyInvalid;

  const handleClose = useCallback(() => {
    if (busy) return;
    resetForm();
    onClose();
  }, [busy, onClose, resetForm]);

  const handleCancelClick = () => {
    if (busy) return;
    if (dirty) {
      setConfirmCancel(true);
      return;
    }
    handleClose();
  };

  const runSubmit = useCallback(async () => {
    if (!canSubmit || submittingRef.current) return;
    submittingRef.current = true;
    setBusy(true);
    setError(null);
    setConfirmCancel(false);
    try {
      const created = await provisionErpWorkspace({
        storeName: storeName.trim(),
        host: address,
        country: country.trim(),
        ...(industry ? { industry } : {}),
        ...(currencyTrimmed ? { currency: currencyTrimmed } : {}),
        ...(timezone.trim() ? { timezone: timezone.trim() } : {}),
        ...(modulesCustomized ? { enabledModules: selectedModules } : {}),
      });
      if (!created?.tenantId) throw new Error('The workspace was not created.');
      if (invites.length > 0 && created.companyId) {
        await sendInitialWorkspaceInvites(created.tenantId, created.companyId, invites);
      }
      invalidateErpResources('pad:workspaces');
      resetForm();
      onCreated({
        tenantId: created.tenantId,
        ...(created.companyId ? { companyId: created.companyId } : {}),
      });
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Could not create the workspace.');
    } finally {
      submittingRef.current = false;
      setBusy(false);
    }
  }, [
    address,
    canSubmit,
    country,
    currencyTrimmed,
    industry,
    invites,
    modulesCustomized,
    onCreated,
    resetForm,
    selectedModules,
    storeName,
    timezone,
  ]);

  const onFormSubmit = (event: FormEvent) => {
    event.preventDefault();
    void runSubmit();
  };

  const quotaPill =
    typeof maxOwned === 'number' && maxOwned > 0 ? (
      <span
        className={cn(
          chromeText.xs,
          'rounded-full border border-border-muted bg-surface-75 px-2.5 py-0.5 font-mono text-ink2 tabular-nums',
        )}
      >
        {`${ownedCount ?? 0} / ${maxOwned}`}
      </span>
    ) : null;

  const subdomainError = hostUnavailable
    ? hostRefusalMessage(address, hostRead.data?.reason)
    : hostInvalid && slug.length > 0
      ? 'Use at least 3 lowercase letters, digits, or hyphens.'
      : undefined;
  const subdomainHint = hostVerified ? undefined : 'Lowercase letters, digits, and hyphens.';

  const identityReady = Boolean(storeName.trim()) && hostValidFormat && !hostUnavailable;
  const identityMissingCount =
    (storeName.trim() ? 0 : 1) + (hostValidFormat && !hostUnavailable ? 0 : 1);
  const regionReady = Boolean(country.trim()) && !currencyInvalid;
  const stepTabItems = buildWorkspaceStepTabs({
    subdomainError,
    identityReady,
    identityMissingCount,
    address,
    currencyInvalid,
    regionReady,
    resolvedCurrency,
    resolvedTimezone,
    selectedModulesCount: selectedModules.length,
    invitesCount: invites.length,
  });
  const nextStepLabel =
    tabs.nextTabId === 'region'
      ? 'Region & Tax'
      : tabs.nextTabId === 'team'
        ? 'Modules & Team'
        : undefined;
  const jumpToMissing = nextMissing
    ? () => {
        if (nextMissing.tab !== tabs.activeTab) {
          tabs.setActiveTab(nextMissing.tab);
          window.requestAnimationFrame(() =>
            nextMissing.ref.current?.focus({ preventScroll: false }),
          );
        } else {
          nextMissing.ref.current?.focus({ preventScroll: false });
        }
      }
    : undefined;

  return (
    <SidePanel
      open={open}
      onClose={handleClose}
      size="large"
      expandable
      title="New workspace"
      description="Create an isolated company with its own ledger, staff access, and dedicated subdomain."
      leading={
        <span aria-hidden="true" className="erp-chip size-9 text-accent">
          <Building2Icon className="size-4" strokeWidth={1.6} />
        </span>
      }
      headerActions={quotaPill}
      scrollResetKey={tabs.activeTab}
      tabs={
        <DialogStepTabs
          idPrefix={formId}
          surface="studio"
          aria-label="Workspace setup sections"
          items={stepTabItems}
          value={tabs.activeTab}
          onChange={tabs.setActiveTab}
        />
      }
      defaultSideRailOpen
      sideRailToggleLabel="Templates"
      sideRailCount={INDUSTRY_PRESETS.length}
      sideRail={
        <DialogTemplateRail
          title="Industry starters"
          items={INDUSTRY_PRESETS}
          activeId={industry || null}
          onSelect={(item) => {
            const nextIndustry = item.id === industry ? '' : item.id;
            selectIndustryPreset(nextIndustry);
            const preset = INDUSTRY_PRESETS.find((entry) => entry.id === nextIndustry);
            if (preset && !storeName.trim()) {
              setStoreName(preset.sampleName);
              setHost(null);
            }
          }}
        />
      }
      dirty={dirty}
      busy={busy}
      discardMessage="Discard unsaved workspace details?"
      discardKeepLabel="Keep editing"
      discardConfirmLabel="Discard"
      onSubmitShortcut={() => {
        if (canSubmit) void runSubmit();
      }}
      shortcutHint={
        confirmCancel ? (
          <span className="text-[12.5px] font-medium text-ink">
            Discard unsaved workspace details?
          </span>
        ) : null
      }
      bodyClassName="px-5 py-4 sm:px-6 sm:py-5"
      footer={
        confirmCancel ? (
          <>
            <Btn variant="ghost" size="sm" onClick={() => setConfirmCancel(false)}>
              Keep editing
            </Btn>
            <Btn variant="danger" size="sm" onClick={handleClose}>
              Discard
            </Btn>
          </>
        ) : (
          <DialogStepFooter
            stepIndex={tabs.stepIndex}
            stepCount={tabs.stepCount}
            nextStepLabel={nextStepLabel}
            onBack={tabs.goBack}
            onNext={tabs.goNext}
            onCancel={handleCancelClick}
            leading={<DialogShortcutHint label="to create" />}
            formId={formId}
            submitLabel="Create workspace"
            submittingLabel="Creating workspace…"
            submitIcon={<PlusIcon className="size-3.5" />}
            submitDisabled={!canSubmit}
            submitting={busy}
            allowEarlySubmit={canSubmit}
          />
        )
      }
    >
      <form id={formId} onSubmit={onFormSubmit} aria-busy={busy} className="flex flex-col">
        <div className="mb-4 flex flex-wrap items-center justify-between gap-2">
          <FormProgressPill
            completed={completedRequired}
            total={3}
            nextLabel={nextMissing?.label}
            onJumpNext={jumpToMissing}
          />
          <span className={cn(chromeText.xs, 'text-ink3')}>You become the workspace owner</span>
        </div>

        <WorkspacePreviewCard
          storeName={storeName}
          address={address}
          previewHost={previewHost}
          industryLabel={selectedPreset?.shortLabel ?? 'Standard ERP'}
          currency={resolvedCurrency}
          timezone={resolvedTimezone}
          taxLabel={resolvedTaxLabel}
          hostState={hostState}
        />

        {error && (
          <div className="mt-4">
            <ErpFormError>{error}</ErpFormError>
          </div>
        )}

        {tabs.activeTab === 'identity' ? (
          <div className="flex flex-col" {...dialogTabPanelProps(formId, 'identity')}>
            <SheetSection
              className="pt-5"
              title="Workspace identity"
              description="Choose the company display name and web address your team will open."
            >
              <div className="flex flex-col gap-3.5">
                <Field label="Business name">
                  <TextInput
                    ref={storeNameRef}
                    autoFocus
                    autoComplete="organization"
                    value={storeName}
                    onChange={(e) => {
                      setStoreName(e.target.value);
                      setConfirmCancel(false);
                    }}
                    placeholder="Acme Trading"
                    className="border-border-control bg-field hover:border-border-control-hover"
                    required
                  />
                </Field>

                <WorkspaceSubdomainField
                  inputRef={hostRef}
                  slug={slug}
                  address={address}
                  storeName={storeName}
                  hostEdited={hostEdited}
                  domainSuffix={domainSuffix}
                  previewHost={previewHost}
                  subdomainError={subdomainError}
                  subdomainHint={subdomainHint}
                  checkingHost={checkingHost}
                  hostVerified={hostVerified}
                  hostUnavailable={hostUnavailable}
                  onChange={(next) => {
                    setConfirmCancel(false);
                    setHost(next);
                  }}
                  onSync={() => setHost(null)}
                />
              </div>
            </SheetSection>
          </div>
        ) : null}

        {tabs.activeTab === 'region' ? (
          <div className="flex flex-col" {...dialogTabPanelProps(formId, 'region')}>
            <CreateWorkspaceRegionSection
              countryRef={countryRef}
              country={country}
              currency={currency}
              timezone={timezone}
              matchedCountry={matchedCountry}
              currencyInvalid={currencyInvalid}
              quickCountries={quickCountries}
              onChangeCountry={(value) => {
                setCountry(value);
                setConfirmCancel(false);
              }}
              onChangeCurrency={(value) => {
                setCurrency(value);
                setConfirmCancel(false);
              }}
              onChangeTimezone={(value) => {
                setTimezone(value);
                setConfirmCancel(false);
              }}
            />
          </div>
        ) : null}

        {tabs.activeTab === 'team' ? (
          <div className="flex flex-col" {...dialogTabPanelProps(formId, 'team')}>
            <SheetSection
              title="Business model"
              description="Optional preset that shapes starter workflows and module defaults."
            >
              <PillChoiceGroup
                aria-label="Business model"
                value={industry}
                allowEmpty
                onChange={(next) => selectIndustryPreset(next)}
                options={INDUSTRY_PRESETS.map((item) => ({
                  value: item.id,
                  label: item.shortLabel,
                  description: item.description,
                }))}
              />
              {selectedPreset ? (
                <p className={cn(chromeText.xs, 'm-0 text-ink3')}>{selectedPreset.description}</p>
              ) : null}
            </SheetSection>

            <SheetSeparator />

            <CreateWorkspaceModulesSection
              selectedModules={selectedModules}
              onToggleModule={toggleStarterModule}
              invites={invites}
              onChangeInvites={(next) => {
                setInvites(next);
                setConfirmCancel(false);
              }}
            />
          </div>
        ) : null}
      </form>
    </SidePanel>
  );
}
