import { useEffect, useRef, useState, type ReactElement, type ReactNode } from 'react';
import {
  CheckCircle2Icon,
  CircleAlertIcon,
  CircleOffIcon,
  PackageIcon,
  PowerIcon,
} from 'lucide-react';
import { bundlePreview, packNextSteps } from '@linearbits/industry-packs';
import {
  Btn,
  Chip,
  chromeText,
  cn,
  EmptyStatePresentational,
  focusRing,
  INPUT_CLS,
  Skeleton,
  useToast,
} from '@linearbits/sdk/ui';
import { countOf, formatCount } from '@erp/kit/format';
import { matchTerms } from '@erp/kit/termSearch';
import { erpRequest } from '@erp-platform/api/client';
import { unwrapData } from '@erp-platform/api/http';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import { useReviewResource } from '@erp/components/useReviewResource';
import { useErpCan } from '@erp/hooks/useErpSession';
import { useQueryParam } from '@erp/hooks/useQueryParam';
import { LoadFailed as LoadFailedLine } from '@erp/components/CommerceBlocks';
import { ErpFormError } from '@erp/components/ErpFormError';
import { ErpPage, ErpPanel } from '@erp/components/ErpPage';
import { LoadFailed, NoMatches, SearchField } from '@erp/components/HubParts';
import { ErpColumns, ErpStack, ErpToolbar } from '@erp/components/PageKit';
import { RefreshButton } from '@erp/components/RefreshButton';
import { Sheet } from '@erp/components/Sheet';
import {
  BUNDLE_KINDS,
  countPackResult,
  readIndustryPacks,
  readPackApplyResult,
  type IndustryPack,
  type PackApplyResult,
  type PackItemResult,
  type PackItemStatus,
} from '../lib/catalog';
import { errorText } from '../lib/requests';
import { GroupTitle } from '../components/TemplateParts';

interface StatusLook {
  readonly label: string;
  readonly tone: 'good' | 'accent' | 'muted' | 'bad';
  readonly icon?: ReactElement;
}

const STATUS: Record<PackItemStatus, StatusLook> = {
  applied: { label: 'Applied', tone: 'good' },
  already_present: { label: 'Already there', tone: 'accent' },
  skipped: { label: 'Skipped', tone: 'muted', icon: <CircleOffIcon className="size-3" /> },
  failed: { label: 'Failed', tone: 'bad', icon: <CircleAlertIcon className="size-3" /> },
};

const PACKS_TEMPLATE = '18rem minmax(0, 1fr)';

function hasCompleteResult(pack: IndustryPack, result: PackApplyResult) {
  const covered = (expected: readonly { id: string }[], items: readonly PackItemResult[]) => {
    const ids = new Set(items.map((item) => item.id));
    return ids.size === items.length && expected.every((item) => ids.has(item.id));
  };
  return (
    result.pack === pack.id &&
    covered(pack.apps, result.apps) &&
    covered(pack.bundles, result.bundles)
  );
}

/** What one bundle does once it is there; nothing for a bundle this version does not know. */
function BundleDetails({ id }: { readonly id: string }) {
  const preview = bundlePreview(id);
  if (!preview) return null;
  return (
    <details className={cn(chromeText.xs, 'text-ink2')}>
      <summary className={cn(focusRing, 'cursor-pointer')}>What it does</summary>
      <p className="mt-1">{preview.when}</p>
      <ul className="list-disc ps-5">
        {preview.does.map((line) => (
          <li key={line}>{line}</li>
        ))}
      </ul>
      {preview.receipt && (
        <ol
          aria-label="The receipt from top to bottom"
          className="my-1 rounded-[var(--radius)] border border-dashed border-edge px-3 py-2 text-center"
        >
          {preview.receipt.map((line) => (
            <li key={line}>{line}</li>
          ))}
        </ol>
      )}
      <p className="text-ink3">{preview.arrives}</p>
    </details>
  );
}

/** The pack's apps and bundles: what applying it turns on and creates. */
function PackContents({ pack }: { readonly pack: IndustryPack }) {
  return (
    <>
      <section aria-label="Apps in this pack" className="flex flex-col gap-1.5">
        <GroupTitle>Apps</GroupTitle>
        <div className="flex flex-wrap gap-1.5">
          {pack.apps.map((app) =>
            app.enabled ? (
              <Chip key={app.id} tone="good">{`${app.title} · on`}</Chip>
            ) : (
              <Chip
                key={app.id}
                tone="accent"
                icon={<PowerIcon className="size-3" />}
              >{`${app.title} · turns on`}</Chip>
            ),
          )}
        </div>
      </section>
      <section aria-label="What the pack creates" className="flex flex-col gap-1.5">
        <GroupTitle>Creates</GroupTitle>
        <ul className="divide-y divide-edge rounded-[var(--radius)] border border-edge">
          {pack.bundles.map((bundle) => (
            <li key={bundle.id} className="flex flex-col gap-0.5 px-3 py-2">
              <span className="flex flex-wrap items-center gap-2">
                <span className={cn(chromeText.sm, 'font-medium text-ink')}>{bundle.name}</span>
                <Chip tone="muted">{BUNDLE_KINDS[bundle.kind] ?? bundle.kind}</Chip>
              </span>
              {bundle.description && (
                <span className={cn(chromeText.xs, 'text-ink3')}>{bundle.description}</span>
              )}
              <BundleDetails id={bundle.id} />
            </li>
          ))}
        </ul>
      </section>
    </>
  );
}

function ResultRows({
  title,
  items,
}: {
  readonly title: string;
  readonly items: readonly PackItemResult[];
}) {
  return (
    <section aria-label={title} className="flex flex-col gap-1.5">
      <GroupTitle>{title}</GroupTitle>
      <ul className="divide-y divide-edge rounded-[var(--radius)] border border-edge">
        {items.map((item) => {
          const status = STATUS[item.status];
          return (
            <li key={item.id} className="flex flex-wrap items-center gap-2 px-3 py-2">
              <span className={cn(chromeText.sm, 'min-w-0 flex-1 text-ink')}>
                {item.name}
                {item.reason && (
                  <span className={cn(chromeText.xs, 'block text-ink3')}>{item.reason}</span>
                )}
              </span>
              <Chip tone={status.tone} {...(status.icon ? { icon: status.icon } : {})}>
                {status.label}
              </Chip>
            </li>
          );
        })}
      </ul>
    </section>
  );
}

/**
 * `/erp/templates/packs`: industry starter packs (`GET /plugins/packs`).
 * Applying one (`POST /plugins/packs/{id}/apply`, platform:manage) turns its
 * apps on for the company and creates its receipt templates, draft business
 * rules and switched-off workflows; applying again adds only what is missing.
 */
export default function IndustryPacksPage() {
  const toast = useToast();
  const can = useErpCan();
  const canManage = can('platform:manage');
  const [packParam, setPackParam] = useQueryParam('pack', '');
  const [query, setQuery] = useState('');
  const [readiness, setReadiness] = useState('');
  const [kind, setKind] = useState('');
  const [showContents, setShowContents] = useState(false);
  const applying = useRef(false);
  const [confirming, setConfirming] = useState<IndustryPack | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<{ packId: string; message: string } | null>(null);
  const [results, setResults] = useState<ReadonlyMap<string, PackApplyResult>>(new Map());
  const packs = useReviewResource('templates:packs', async (signal) =>
    readIndustryPacks(unwrapData(await erpRequest('/api/v1/plugins/packs', { signal }))),
  );
  const list = packs.data ?? [];
  const matches = matchTerms(query);
  const visible = list.filter(
    (p) =>
      (!readiness || p.apps.some((app) => !app.enabled) === (readiness === 'missing')) &&
      (!kind || p.bundles.some((bundle) => bundle.kind === kind)) &&
      matches(
        p.name,
        p.description,
        ...p.industries,
        ...p.apps.map((app) => app.title),
        ...p.bundles.map((item) => item.name),
      ),
  );
  const pack = visible.find((p) => p.id === packParam) ?? visible[0] ?? null;
  const packError = packs.lastError ?? packs.error;
  const ready = !packs.loading && !packError && !packs.previous;
  const reviewing = canManage && ready && pack !== null && confirming === pack;
  useEffect(() => {
    if (!reviewing) setConfirming(null);
  }, [reviewing]);
  const shownResult = pack ? results.get(pack.id) : undefined;

  const choose = (id: string) => {
    setPackParam(id);
    setShowContents(false);
  };

  const apply = async () => {
    if (!reviewing || !pack || busy || applying.current) return;
    applying.current = true;
    setBusy(true);
    setError(null);
    try {
      const language =
        typeof document !== 'undefined' &&
        document.documentElement.lang.toLowerCase().startsWith('ar')
          ? 'ar'
          : 'en';
      const applied = readPackApplyResult(
        unwrapData(
          await erpRequest(`/api/v1/plugins/packs/${encodeURIComponent(pack.id)}/apply`, {
            method: 'POST',
            body: { language },
          }),
        ),
      );
      if (!hasCompleteResult(pack, applied)) {
        throw new Error(
          'The application result was incomplete. Refresh the pack before trying again.',
        );
      }
      setResults((old) => new Map(old).set(pack.id, applied));
      setShowContents(false);
      const counts = countPackResult(applied);
      toast.push(
        `${pack.name}: ${formatCount(counts.applied)} applied, ${formatCount(counts.already_present)} already there, ${formatCount(counts.skipped)} skipped` +
          (counts.failed ? `, ${formatCount(counts.failed)} failed` : ''),
        counts.failed ? 'error' : counts.skipped ? 'info' : 'success',
      );
    } catch (err) {
      setError({ packId: pack.id, message: errorText(err, 'The pack could not be applied.') });
    } finally {
      applying.current = false;
      // The server turns apps on one at a time, so even a failed apply may
      // have turned some on: re-read the apps and the navigation either way.
      invalidateErpResources('templates:packs');
      invalidateErpResources('settings:apps');
      invalidateErpResources('bootstrap');
      setBusy(false);
      setConfirming(null);
    }
  };

  let content: ReactNode;
  if (packs.error && !packs.data) {
    content = (
      <LoadFailed title="Could not load the packs" error={packs.error} onRetry={packs.reload} />
    );
  } else if (!packs.data) {
    content = (
      <ErpColumns template={PACKS_TEMPLATE}>
        <ErpStack tight aria-busy="true">
          {Array.from({ length: 3 }, (_, i) => (
            <Skeleton key={i} className="h-20" ariaLabel="Loading the packs" />
          ))}
        </ErpStack>
        <Skeleton className="h-64" />
      </ErpColumns>
    );
  } else if (!pack && list.length > 0) {
    content = (
      <NoMatches
        query={query}
        hint="Try a pack, app or template name."
        onClear={() => {
          setQuery('');
          setKind('');
          setReadiness('');
        }}
      />
    );
  } else if (!pack) {
    content = (
      <EmptyStatePresentational
        icon={PackageIcon}
        title="No industry packs yet"
        description="This server offers no starter packs. Refresh to look again."
      />
    );
  } else {
    content = (
      <ErpColumns template={PACKS_TEMPLATE}>
        <ErpStack
          as="ul"
          tight
          aria-label="Industry packs"
          className="-m-1 max-h-[36dvh] overflow-y-auto p-1 lg:sticky lg:top-0 lg:max-h-[calc(100dvh-8rem)]"
        >
          {visible.map((p) => {
            const active = p.id === pack.id;
            const enabled = p.apps.filter((app) => app.enabled).length;
            return (
              <li key={p.id}>
                <button
                  tabIndex={busy ? -1 : 0}
                  type="button"
                  aria-pressed={active}
                  disabled={busy}
                  onClick={() => choose(p.id)}
                  className={cn(
                    focusRing,
                    'flex w-full flex-col gap-1 rounded-[var(--radius)] border px-3 py-2 text-start',
                    active
                      ? 'border-[var(--eh-line)] bg-[var(--eh-soft)]'
                      : 'border-edge bg-panel hover:bg-panel2',
                  )}
                >
                  <span className="flex items-center justify-between gap-2">
                    <span className={cn(chromeText.sm, 'font-semibold text-ink')}>{p.name}</span>
                    {enabled > 0 && enabled === p.apps.length && (
                      <CheckCircle2Icon
                        role="img"
                        aria-label="All its apps are on"
                        className="size-4 shrink-0 text-good"
                      />
                    )}
                  </span>
                  <span className={cn(chromeText.xs, 'line-clamp-2 text-ink3')}>
                    {p.description}
                  </span>
                  <span className={cn(chromeText.xs, 'text-ink3 tabular-nums')}>
                    {p.apps.length > 0 &&
                      `${formatCount(enabled)} of ${countOf(p.apps.length, 'app')} on · `}
                    {countOf(p.bundles.length, 'item')} to create
                  </span>
                </button>
              </li>
            );
          })}
        </ErpStack>

        <ErpPanel
          title={pack.name}
          collapsible={false}
          landmark
          padded
          resetKeys={[pack.id]}
          actions={
            canManage ? (
              <Btn
                variant="primary"
                size="xs"
                icon={<PowerIcon className="size-3.5" />}
                disabled={busy || !ready}
                onClick={() => setConfirming(pack)}
              >
                Apply pack
              </Btn>
            ) : (
              <Chip tone="muted">An administrator applies packs</Chip>
            )
          }
        >
          <ErpStack>
            <p className={cn(chromeText.sm, 'text-ink2')}>{pack.description}</p>
            {error?.packId === pack.id && <ErpFormError>{error.message}</ErpFormError>}
            {shownResult && (
              <Btn
                size="sm"
                variant="quiet"
                className="self-start"
                onClick={() => setShowContents(!showContents)}
              >
                {showContents ? 'Show last result' : 'Review pack contents'}
              </Btn>
            )}
            {shownResult && !showContents ? (
              <>
                <ResultRows title="Apps" items={shownResult.apps} />
                <ResultRows title="Created" items={shownResult.bundles} />
                <section aria-label="What to do next" className="flex flex-col gap-1.5">
                  <GroupTitle>What to do next</GroupTitle>
                  <ol className={cn(chromeText.sm, 'list-decimal ps-5 text-ink2')}>
                    {packNextSteps({ bundleIds: pack.bundles.map((item) => item.id) }).map(
                      (step) => (
                        <li key={step}>{step}</li>
                      ),
                    )}
                  </ol>
                </section>
              </>
            ) : (
              <PackContents pack={pack} />
            )}
          </ErpStack>
        </ErpPanel>
      </ErpColumns>
    );
  }

  return (
    <ErpPage
      size="default"
      icon={PackageIcon}
      eyebrow="Templates"
      title="Industry packs"
      description="Starter packs for a kind of business: the apps it needs, with receipt templates, business rules and workflows to start from."
      actions={
        <RefreshButton
          loading={packs.loading}
          onClick={packs.reload}
          updatedAt={packs.updatedAt ?? null}
        />
      }
    >
      <ErpStack>
        {packError && packs.data && (
          <LoadFailedLine quiet what="the packs" error={packError} onRetry={packs.reload} />
        )}
        {(list.length > 1 || query) && (
          <ErpToolbar
            label="Find industry packs"
            start={
              <>
                <SearchField
                  label="Search packs"
                  value={query}
                  onChange={setQuery}
                  onClear={() => setQuery('')}
                  className="w-full max-w-sm"
                  slashFocus
                />
                <select
                  aria-label="App readiness"
                  className={cn(INPUT_CLS, 'w-auto')}
                  value={readiness}
                  onChange={(event) => setReadiness(event.target.value)}
                >
                  <option value="">Any app status</option>
                  <option value="missing">Apps to enable</option>
                  <option value="ready">All apps on</option>
                </select>
                <select
                  aria-label="Creates"
                  className={cn(INPUT_CLS, 'w-auto')}
                  value={kind}
                  onChange={(event) => setKind(event.target.value)}
                >
                  <option value="">Any bundle type</option>
                  {Object.entries(BUNDLE_KINDS).map(([value, label]) => (
                    <option key={value} value={value}>
                      {label}
                    </option>
                  ))}
                </select>
                {(kind || readiness) && (
                  <Btn
                    variant="quiet"
                    onClick={() => {
                      setKind('');
                      setReadiness('');
                    }}
                  >
                    Reset filters
                  </Btn>
                )}
              </>
            }
            end={
              <span role="status" className={cn(chromeText.sm, 'erp-num text-ink2')}>
                {formatCount(visible.length)} of {countOf(list.length, 'pack')}
              </span>
            }
          />
        )}
        {content}
      </ErpStack>
      <Sheet
        size="lg"
        open={reviewing}
        onClose={busy ? () => undefined : () => setConfirming(null)}
        title={pack ? `Apply the ${pack.name}` : 'Apply pack'}
        subtitle="What applying it changes in this company"
        footer={
          <>
            <Btn variant="quiet" disabled={busy} onClick={() => setConfirming(null)}>
              Not now
            </Btn>
            <Btn
              variant="primary"
              loading={busy}
              icon={<PowerIcon className="size-3.5" />}
              onClick={() => void apply()}
            >
              Apply pack
            </Btn>
          </>
        }
      >
        {pack && (
          <ErpStack className={chromeText.sm}>
            <PackContents pack={pack} />
            <p className={cn(chromeText.xs, 'text-ink3')}>
              Workflows arrive switched off and business rules as drafts to publish. Anything the
              company already has is left as it is.
            </p>
          </ErpStack>
        )}
      </Sheet>
    </ErpPage>
  );
}
