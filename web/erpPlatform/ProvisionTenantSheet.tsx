import { useId, useMemo, useState, type FormEvent } from 'react';
import {
  Btn,
  Chip,
  DialogStepFooter,
  DialogStepTabs,
  DialogTemplateRail,
  dialogTabPanelProps,
  Field,
  FormProgressPill,
  LivePreviewBlock,
  PillChoiceGroup,
  Sheet,
  SheetCancel,
  SyntaxClauseChip,
  TextInput,
  useDialogTabs,
  useToast,
  type DialogStepTabItem,
  type DialogTemplateItem,
} from '@linearbits/sdk/ui';
import { CountryFields, countryReady, countryRequest, type CountryChoice } from './CountryFields';
import { checkTenantHostAvailability, provisionNewTenant } from './api/platformApi';
import { invalidateErpResources } from './api/useErpResource';
import { usePlatformDraft, type RegisterPlatformDraft } from './usePlatformDraft';

const NO_PLACE: CountryChoice = { country: '', other: false, currency: '' };
const DEFAULT_INDUSTRY = 'retail';
const DISCARD_BODY = 'Closing discards the details you entered for this workspace.';

const INDUSTRY_TEMPLATES: readonly (DialogTemplateItem & {
  readonly id: string;
  readonly sampleName: string;
})[] = [
  {
    id: 'retail',
    badge: 'RETAIL',
    badgeTone: 'accent',
    title: 'Retail & POS',
    description: 'Barcode catalog, inventory ledger, receipts, gift cards, and till sessions.',
    sampleName: 'Spice House Market',
  },
  {
    id: 'fnb',
    badge: 'F&B',
    badgeTone: 'warn',
    title: 'Café / Restaurant',
    description: 'Modifiers, split checks, shift tips, recipe stock, and table orders.',
    sampleName: 'Roast & Crumb Café',
  },
  {
    id: 'wholesale',
    badge: 'B2B',
    badgeTone: 'good',
    title: 'B2B Wholesale',
    description: 'Quotes, credit terms, purchase orders, tiered pricing, and multi-warehouse.',
    sampleName: 'Northline Supply Co',
  },
  {
    id: 'ecommerce',
    badge: 'WEB',
    badgeTone: 'accent',
    title: 'E-commerce / Online',
    description: 'Storefront checkout, fulfillment batches, returns, and tax zones.',
    sampleName: 'Kindred Goods',
  },
  {
    id: 'services',
    badge: 'SVC',
    badgeTone: 'muted',
    title: 'Services & Bookings',
    description: 'Appointments, retainers, time tracking, milestone invoices, and deposits.',
    sampleName: 'Meridian Studio',
  },
];

function slugifyHost(name: string): string {
  return name
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, '-')
    .replace(/^-+|-+$/g, '')
    .slice(0, 48);
}

/**
 * The platform console's form for a new tenant workspace. The operator names
 * its owner by email: a workspace nobody owns has nobody to run it, and the
 * operator never owns one.
 */
export function ProvisionTenantSheet({
  open,
  onClose,
  onDraftGuard,
  baseDomain,
}: {
  readonly open: boolean;
  readonly onClose: () => void;
  readonly onDraftGuard?: RegisterPlatformDraft | undefined;
  readonly baseDomain?: string | undefined;
}) {
  const toast = useToast();
  const formId = useId();
  const [busy, setBusy] = useState(false);
  const tabIds = useMemo(() => ['identity', 'setup'] as const, []);
  const tabs = useDialogTabs(tabIds, { resetKey: open });
  const [storeName, setStoreName] = useState('');
  const [ownerEmail, setOwnerEmail] = useState('');
  const [host, setHost] = useState('');
  const [hostEdited, setHostEdited] = useState(false);
  const [industry, setIndustry] = useState(DEFAULT_INDUSTRY);
  const [place, setPlace] = useState(NO_PLACE);
  const [phone, setPhone] = useState('');
  const [hostCheck, setHostCheck] = useState<{
    checked: string;
    available: boolean;
    reason?: string | undefined;
  } | null>(null);
  const [checkingHost, setCheckingHost] = useState(false);

  const dirty =
    open &&
    ([storeName, ownerEmail, host, phone, place.country, place.currency].some(
      (value) => value.trim() !== '',
    ) ||
      place.other ||
      industry !== DEFAULT_INDUSTRY);
  const { prompt } = usePlatformDraft(dirty, onDraftGuard, DISCARD_BODY);

  const close = () => {
    setStoreName('');
    setOwnerEmail('');
    setHost('');
    setHostEdited(false);
    setIndustry(DEFAULT_INDUSTRY);
    setPlace(NO_PLACE);
    setPhone('');
    setHostCheck(null);
    onClose();
  };

  const completedRequired = [
    storeName.trim(),
    ownerEmail.trim(),
    host.trim(),
    countryReady(place) ? 'ok' : '',
  ].filter(Boolean).length;
  const nextRequiredLabel = !storeName.trim()
    ? 'Store name'
    : !ownerEmail.trim()
      ? 'Owner email'
      : !host.trim()
        ? 'Subdomain host'
        : !countryReady(place)
          ? 'Country & currency'
          : undefined;

  const canSubmit =
    !busy &&
    Boolean(storeName.trim()) &&
    Boolean(host.trim()) &&
    Boolean(ownerEmail.trim()) &&
    countryReady(place);

  const selectedIndustry = useMemo(
    () => INDUSTRY_TEMPLATES.find((item) => item.id === industry) ?? INDUSTRY_TEMPLATES[0]!,
    [industry],
  );

  const handleCheckHost = async () => {
    const clean = host
      .trim()
      .toLowerCase()
      .replace(/[^a-z0-9-]/g, '');
    if (!clean) return;
    setHost(clean);
    setCheckingHost(true);
    try {
      const res = await checkTenantHostAvailability(clean);
      setHostCheck({ checked: clean, available: Boolean(res.available), reason: res.reason });
    } catch (err) {
      toast.push(err instanceof Error ? err.message : 'Host check failed.', 'error');
    } finally {
      setCheckingHost(false);
    }
  };

  const handleProvision = async (e: FormEvent) => {
    e.preventDefault();
    if (!storeName.trim() || !host.trim() || !ownerEmail.trim()) return;
    setBusy(true);
    try {
      await provisionNewTenant({
        store_name: storeName.trim(),
        host: host.trim().toLowerCase(),
        owner_email: ownerEmail.trim().toLowerCase(),
        industry,
        ...countryRequest(place),
        phone: phone.trim() || undefined,
      });
      toast.push(`Provisioned workspace "${storeName.trim()}".`, 'success');
      close();
      invalidateErpResources('platform:tenants');
    } catch (err) {
      toast.push(err instanceof Error ? err.message : 'Tenant provisioning failed.', 'error');
    } finally {
      setBusy(false);
    }
  };

  const identityDone = [storeName.trim(), ownerEmail.trim(), host.trim()].filter(Boolean).length;
  const hostBad = Boolean(hostCheck && !hostCheck.available);
  const setupReady = countryReady(place);
  const stepTabItems: readonly DialogStepTabItem<'identity' | 'setup'>[] = [
    {
      id: 'identity',
      label: 'Identity & Owner',
      description: hostBad
        ? 'Host unavailable'
        : identityDone === 3
          ? '3 required ready'
          : `${3 - identityDone} required`,
      status: hostBad ? 'error' : identityDone === 3 ? 'complete' : 'pending',
    },
    {
      id: 'setup',
      label: 'Industry & Region',
      description: setupReady
        ? `${selectedIndustry.badge ?? industry} · Ready`
        : 'Country required',
      status: setupReady ? 'complete' : 'pending',
    },
  ];

  return (
    <>
      <Sheet
        open={open}
        onClose={close}
        dirty={dirty}
        discardBody={DISCARD_BODY}
        busy={busy}
        title="Provision new tenant workspace"
        subtitle="Creates a tenant, initial company, chart of accounts, and default tax/industry setup."
        scrollResetKey={tabs.activeTab}
        tabs={
          <DialogStepTabs
            idPrefix={formId}
            surface="overlay"
            aria-label="Provision tenant sections"
            items={stepTabItems}
            value={tabs.activeTab}
            onChange={tabs.setActiveTab}
          />
        }
        shortcutHint={null}
        defaultSideRailOpen
        sideRailToggleLabel="Templates"
        sideRailCount={INDUSTRY_TEMPLATES.length}
        sideRail={
          <DialogTemplateRail
            title="Industry templates"
            items={INDUSTRY_TEMPLATES}
            activeId={industry}
            onSelect={(item) => {
              setIndustry(item.id);
              const tpl = INDUSTRY_TEMPLATES.find((entry) => entry.id === item.id);
              if (tpl && !storeName.trim()) {
                setStoreName(tpl.sampleName);
                if (!hostEdited) setHost(slugifyHost(tpl.sampleName));
              }
            }}
          />
        }
        onSubmitShortcut={() => {
          if (canSubmit) {
            void handleProvision({ preventDefault: () => undefined } as FormEvent);
          }
        }}
        footer={
          <DialogStepFooter
            stepIndex={tabs.stepIndex}
            stepCount={tabs.stepCount}
            nextStepLabel={tabs.nextTabId === 'setup' ? 'Industry & Region' : undefined}
            onBack={tabs.goBack}
            onNext={tabs.goNext}
            cancel={<SheetCancel />}
            formId="provision-tenant-form"
            submitLabel="Provision workspace"
            submittingLabel="Provisioning…"
            submitDisabled={!canSubmit}
            submitting={busy}
            allowEarlySubmit={canSubmit}
          />
        }
      >
        <form
          id="provision-tenant-form"
          onSubmit={(e) => void handleProvision(e)}
          className="flex flex-col gap-3.5"
        >
          <FormProgressPill
            completed={completedRequired}
            total={4}
            nextLabel={nextRequiredLabel}
            onJumpNext={
              nextRequiredLabel
                ? () =>
                    tabs.setActiveTab(
                      nextRequiredLabel === 'Country & currency' ? 'setup' : 'identity',
                    )
                : undefined
            }
          />
          {tabs.activeTab === 'identity' ? (
            <div className="flex flex-col gap-3.5" {...dialogTabPanelProps(formId, 'identity')}>
              <Field label="Store / workspace name" required>
                <TextInput
                  value={storeName}
                  onChange={(e) => {
                    const next = e.target.value;
                    setStoreName(next);
                    if (!hostEdited) {
                      setHost(slugifyHost(next));
                      setHostCheck(null);
                    }
                  }}
                  placeholder="e.g. Spice House Market"
                  required
                />
              </Field>
              <Field
                label="Owner email"
                afterLabel={<SyntaxClauseChip>admin</SyntaxClauseChip>}
                required
                hint="The owner signs in with LinearBits at this address and runs the workspace."
              >
                <TextInput
                  type="email"
                  value={ownerEmail}
                  onChange={(e) => setOwnerEmail(e.target.value)}
                  placeholder="owner@example.com"
                  required
                />
              </Field>
              <Field
                label="Subdomain host"
                afterLabel={
                  <SyntaxClauseChip tone={hostEdited ? 'muted' : 'accent'}>
                    {hostEdited ? 'custom' : 'auto'}
                  </SyntaxClauseChip>
                }
                required
                hint="Lowercase letters, numbers, and hyphens."
              >
                <div className="flex gap-2">
                  <TextInput
                    value={host}
                    onChange={(e) => {
                      setHostEdited(true);
                      setHost(e.target.value);
                      setHostCheck(null);
                    }}
                    placeholder="spicehouse"
                    className="flex-1 font-mono"
                    required
                  />
                  <Btn
                    type="button"
                    size="sm"
                    variant="quiet"
                    disabled={checkingHost || !host.trim()}
                    onClick={() => void handleCheckHost()}
                  >
                    {checkingHost ? 'Checking…' : 'Check host'}
                  </Btn>
                </div>
                {hostCheck && (
                  <div className="mt-1.5">
                    <Chip tone={hostCheck.available ? 'good' : 'bad'}>
                      {hostCheck.available
                        ? `${hostCheck.checked} is available`
                        : hostCheck.reason || `${hostCheck.checked} is taken`}
                    </Chip>
                  </div>
                )}
              </Field>
            </div>
          ) : (
            <div className="flex flex-col gap-3.5" {...dialogTabPanelProps(formId, 'setup')}>
              <div className="space-y-1.5">
                <div className="flex items-center gap-1.5">
                  <span className="text-[12px] font-semibold uppercase tracking-wide text-ink3">
                    Industry
                  </span>
                  <SyntaxClauseChip>preset</SyntaxClauseChip>
                </div>
                <PillChoiceGroup
                  aria-label="Industry"
                  value={industry}
                  onChange={setIndustry}
                  options={INDUSTRY_TEMPLATES.map((item) => ({
                    value: item.id,
                    label: item.title,
                  }))}
                />
              </div>
              <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
                <CountryFields value={place} onChange={setPlace} />
                <Field label="Phone">
                  <TextInput value={phone} onChange={(e) => setPhone(e.target.value)} />
                </Field>
              </div>
              <LivePreviewBlock
                label="Provisioning preview"
                lockedHint="Use options above to edit"
                lines={[
                  `workspace  "${storeName.trim() || 'your-store'}"`,
                  `url        https://${host.trim().toLowerCase() || 'subdomain'}.${baseDomain?.trim() || (typeof window !== 'undefined' && window.location.hostname && window.location.hostname !== 'localhost' ? window.location.hostname : 'linearbits.com')}`,
                  `owner      ${ownerEmail.trim().toLowerCase() || 'owner@example.com'}`,
                  `template   ${selectedIndustry.title}`,
                ]}
              />
            </div>
          )}
        </form>
      </Sheet>
      {prompt}
    </>
  );
}
