import { useCallback, useEffect, useId, useMemo, useRef, useState, type FormEvent } from 'react';
import { Building2Icon, PlusIcon } from 'lucide-react';
import {
  Btn,
  DialogShortcutHint,
  DialogTemplateRail,
  Field,
  FormProgressPill,
  PillChoiceGroup,
  QuickFillChips,
  SheetSection,
  SheetSeparator,
  SidePanel,
  TextInput,
  chromeText,
  cn,
  type QuickFillOption,
} from '@linearbits/sdk/ui';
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
  const countryListId = useId();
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
    ? { label: 'Business name', ref: storeNameRef }
    : !hostValidFormat || hostUnavailable
      ? { label: 'Subdomain', ref: hostRef }
      : !country.trim()
        ? { label: 'Country', ref: countryRef }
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

  const optionalTag = <span className="leading-[var(--lh-tight,1.25)]">Optional</span>;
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
        ) : (
          <DialogShortcutHint label="to create" />
        )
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
          <>
            <Btn variant="quiet" size="sm" onClick={handleCancelClick} disabled={busy}>
              Cancel
            </Btn>
            <Btn
              variant="primary"
              size="sm"
              type="submit"
              form={formId}
              disabled={!canSubmit}
              loading={busy}
              icon={<PlusIcon className="size-3.5" />}
            >
              {busy ? 'Creating workspace…' : 'Create workspace'}
            </Btn>
          </>
        )
      }
    >
      <form id={formId} onSubmit={onFormSubmit} aria-busy={busy} className="flex flex-col">
        <div className="mb-4 flex flex-wrap items-center justify-between gap-2">
          <FormProgressPill
            completed={completedRequired}
            total={3}
            nextLabel={nextMissing?.label}
            onJumpNext={
              nextMissing
                ? () => nextMissing.ref.current?.focus({ preventScroll: false })
                : undefined
            }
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

        <SheetSeparator />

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

        <SheetSeparator />

        <SheetSection
          title="Country & accounting defaults"
          description="Sets your chart of accounts, local currency, time zone, and standard sales tax."
        >
          <Field
            label="Company country"
            hint={
              matchedCountry
                ? `Applies ${matchedCountry.currency}, ${matchedCountry.timeZone}${matchedCountry.taxRate > 0 ? `, and ${matchedCountry.taxRate}% default tax` : ''}.`
                : 'Defaults to USD and UTC if no country preset matches.'
            }
            quickFill={
              <QuickFillChips
                label="Popular countries"
                options={quickCountries}
                activeValue={country.trim()}
                onPick={(value) => {
                  setCountry(value);
                  setConfirmCancel(false);
                }}
              />
            }
          >
            <TextInput
              ref={countryRef}
              list={countryListId}
              autoComplete="country-name"
              value={country}
              onChange={(e) => {
                setCountry(e.target.value);
                setConfirmCancel(false);
              }}
              placeholder="Egypt"
              className="border-border-control bg-field hover:border-border-control-hover"
              required
            />
          </Field>
          <datalist id={countryListId}>
            {BUSINESS_COUNTRIES.map((item) => (
              <option key={item.name} value={item.name} />
            ))}
          </datalist>

          <div className="grid grid-cols-1 gap-4 pt-1 sm:grid-cols-2">
            <Field
              label="Book currency"
              labelOptional={optionalTag}
              error={currencyInvalid ? 'Enter a 3-letter ISO code (e.g. EGP, USD).' : undefined}
              hint={
                currencyInvalid
                  ? undefined
                  : matchedCountry
                    ? `Blank uses ${matchedCountry.currency}.`
                    : 'Three-letter ISO code.'
              }
            >
              <TextInput
                value={currency}
                maxLength={3}
                pattern="[A-Za-z]{3}"
                onChange={(e) => {
                  setCurrency(e.target.value.toUpperCase());
                  setConfirmCancel(false);
                }}
                placeholder={matchedCountry?.currency ?? 'EGP'}
                className="border-border-control bg-field font-mono uppercase hover:border-border-control-hover"
              />
            </Field>

            <Field
              label="Company time zone"
              labelOptional={optionalTag}
              hint={
                matchedCountry
                  ? `Blank uses ${matchedCountry.timeZone}.`
                  : 'Blank uses country default.'
              }
            >
              <TextInput
                value={timezone}
                onChange={(e) => {
                  setTimezone(e.target.value);
                  setConfirmCancel(false);
                }}
                placeholder={matchedCountry?.timeZone ?? 'Africa/Cairo'}
                className="border-border-control bg-field hover:border-border-control-hover"
              />
            </Field>
          </div>
        </SheetSection>
      </form>
    </SidePanel>
  );
}
