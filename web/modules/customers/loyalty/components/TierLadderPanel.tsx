import { useEffect, useId, useMemo, useRef, useState, type ReactNode } from 'react';
import { Link } from 'react-router-dom';
import {
  ArrowRightIcon,
  ArrowUpRightIcon,
  ChartNoAxesColumnIncreasingIcon,
  PlusIcon,
} from 'lucide-react';
import {
  Btn,
  chromeText,
  cn,
  EmptyState,
  focusRing,
  Meter,
  Skeleton,
  useToast,
} from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import type { ErpRecord } from '@erp/kit/entity';
import { countOf, formatCount, formatPercent, formatQuantity } from '@erp/kit/format';
import { updateEntity } from '@erp-platform/api/client';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import { useErpCan } from '@erp/hooks/useErpSession';
import { useRefLabels } from '@erp/hooks/useRefLabels';
import { ButtonLink } from '@erp/components/ButtonLink';
import { rescueFocus, useFocusRescue } from '@erp/components/focusRescue';
import { LoadFailed } from '@erp/components/HubParts';
import { ErpSection, ErpStack } from '@erp/components/PageKit';
import { Monogram, SeeAll } from '@erp/components/CommerceBlocks';
import { CUSTOMER_REF, customerProfilePath } from '../lib/customerLinks';
import {
  errorText,
  isActiveAccount,
  tierLadder,
  tierMultiplier,
  tierProgress,
  type TierStep,
} from '../lib/loyaltyHub';
import type { ReadState } from '../lib/readState';

function Person({
  account,
  names,
  rowKey,
  children,
}: {
  readonly account: ErpRecord;
  readonly names: ReadonlyMap<string, string>;
  /** Marks a row whose promotion moves it off the list, for the focus rescue. */
  readonly rowKey?: string | undefined;
  readonly children: ReactNode;
}) {
  const customerId = String(account['customer_id'] ?? '');
  const name = names.get(customerId) ?? 'Customer';
  return (
    <li data-row-key={rowKey} className="flex min-h-9 items-center gap-2 py-1">
      <Monogram name={name} size="sm" />
      <Link
        to={customerProfilePath(customerId)}
        className={cn(
          chromeText.sm,
          focusRing,
          'min-w-0 flex-1 truncate rounded text-ink hover:underline',
        )}
      >
        {name}
      </Link>
      {children}
    </li>
  );
}

/** A titled list of people on the ladder (who earned a higher tier, who is closest to the next). */
function PeopleList({ title, children }: { readonly title: string; readonly children: ReactNode }) {
  const headingId = useId();
  return (
    <div>
      <h3 id={headingId} className={cn(chromeText.xs, 'm-0 font-medium text-ink3')}>
        {title}
      </h3>
      <ul aria-labelledby={headingId} className="flex flex-col">
        {children}
      </ul>
    </div>
  );
}

/**
 * The tier ladder (membership tiers by the lifetime points that reach them):
 * how many accounts sit on each step, who is closest to the next, and who
 * already earned a higher tier than they hold, with a one-step promotion.
 */
export function TierLadderPanel({
  accounts,
  accountsState,
  tiers,
  tiersState,
  note,
}: {
  readonly accounts: readonly ErpRecord[];
  readonly accountsState: ReadState;
  /** Membership tiers, once read. */
  readonly tiers: readonly ErpRecord[] | undefined;
  readonly tiersState: ReadState;
  /** Shown under the title when the ladder covers only a sample. */
  readonly note?: string | undefined;
}) {
  const can = useErpCan();
  const toast = useToast();
  const [busy, setBusy] = useState<string | null>(null);
  const stackRef = useRef<HTMLElement>(null);
  const ladderRef = useRef<HTMLOListElement>(null);
  const pressed = useRef<HTMLButtonElement | null>(null);
  const ladder = useMemo(() => tierLadder(tiers ?? []), [tiers]);
  const active = useMemo(() => accounts.filter(isActiveAccount), [accounts]);
  const placed = useMemo(
    () => active.map((account) => ({ account, progress: tierProgress(account, ladder) })),
    [active, ladder],
  );
  const perStep = useMemo(() => {
    const counts = new Map<string | null, number>();
    for (const { progress } of placed) {
      const key = progress.reached?.id ?? null;
      counts.set(key, (counts.get(key) ?? 0) + 1);
    }
    return counts;
  }, [placed]);
  const due = useMemo(() => placed.filter((p) => p.progress.promotable).slice(0, 5), [placed]);
  const close = useMemo(
    () =>
      placed
        .filter((p) => p.progress.next && !p.progress.promotable)
        .sort((a, b) => b.progress.progress - a.progress.progress)
        .slice(0, 5),
    [placed],
  );
  const people = useMemo(() => [...due, ...close].map((p) => p.account), [due, close]);
  const names = useRefLabels(CUSTOMER_REF, people);
  const mayPromote = can('loyalty_accounts:update');
  const tiersPath = erpModulePath('memberships', 'tiers');

  // A promoted member leaves the list with the focused button: focus the next one, else the ladder.
  useFocusRescue(stackRef, { control: '[data-promote]:not(:disabled)', fallback: ladderRef });
  // Every button waits while a promotion runs; give focus back to the pressed one when it ends.
  useEffect(() => {
    if (busy !== null) return;
    rescueFocus(() => pressed.current);
    pressed.current = null;
  }, [busy]);

  const promote = async (account: ErpRecord, step: TierStep) => {
    const id = String(account.id ?? '');
    setBusy(id);
    try {
      await updateEntity('LoyaltyAccount', id, { tier: step.name, tier_id: step.id });
      toast.push(`Moved to ${step.name}`, 'success');
      invalidateErpResources('entity:LoyaltyAccount:');
    } catch (err) {
      toast.push(errorText(err, 'The tier did not change.'), 'error');
    } finally {
      setBusy(null);
    }
  };

  return (
    <ErpSection
      title="Tier ladder"
      icon={ChartNoAxesColumnIncreasingIcon}
      description={ladder.length > 0 ? note : undefined}
      padded
      landmark
      actions={<SeeAll to={tiersPath}>Tiers</SeeAll>}
    >
      {tiersState.error ? (
        <LoadFailed
          title="Could not load tiers."
          error={tiersState.error}
          onRetry={tiersState.onRetry}
          bare
        />
      ) : accountsState.error ? (
        <LoadFailed
          title="Could not load loyalty accounts."
          error={accountsState.error}
          bare
          quiet
        />
      ) : tiersState.loading || accountsState.loading ? (
        <Skeleton className="h-24 w-full" />
      ) : ladder.length === 0 ? (
        <EmptyState
          className="py-4"
          title="No tiers yet"
          hint="Add membership tiers with the points that reach them to see who climbs."
          action={
            can('membership_tiers:create') ? (
              <ButtonLink
                to={`${tiersPath}?new=1`}
                icon={<PlusIcon aria-hidden="true" className="size-3.5" />}
              >
                Add a tier
              </ButtonLink>
            ) : undefined
          }
        />
      ) : (
        <ErpStack tight ref={stackRef}>
          <ol
            ref={ladderRef}
            tabIndex={-1}
            aria-label="Accounts per tier"
            className="flex flex-col gap-1.5"
          >
            {[null, ...ladder].map((step) => {
              const count = perStep.get(step?.id ?? null) ?? 0;
              return (
                <li key={step?.id ?? 'none'} className="flex items-center gap-2">
                  <span className={cn(chromeText.sm, 'w-24 shrink-0 truncate text-ink')}>
                    {step?.name ?? 'Below the first'}
                  </span>
                  <span className={cn(chromeText.xs, 'w-24 shrink-0 text-ink3 tabular-nums')}>
                    {step
                      ? `${formatCount(step.required)}+ pts · ×${formatQuantity(tierMultiplier(step.name))}`
                      : ''}
                  </span>
                  <Meter
                    className="min-w-0 flex-1"
                    value={active.length ? count / active.length : 0}
                    max={1}
                    height={6}
                    tone="accent"
                    label={countOf(count, 'account')}
                  />
                  <span className={cn(chromeText.xs, 'erp-num w-10 shrink-0 text-ink2')}>
                    {formatCount(count)}
                  </span>
                </li>
              );
            })}
          </ol>
          {due.length > 0 && (
            <PeopleList title="Earned a higher tier">
              {due.map(({ account, progress }) => {
                const moving = busy === String(account.id);
                return (
                  <Person
                    key={String(account.id)}
                    account={account}
                    names={names}
                    rowKey={String(account.id)}
                  >
                    <span
                      className={cn(chromeText.xs, 'flex flex-wrap items-center gap-x-1 text-ink3')}
                    >
                      {String(account['tier'] ?? '') || 'No tier'}
                      <ArrowRightIcon aria-hidden="true" className="size-3 rtl:-scale-x-100" />
                      <span className="sr-only">{' to '}</span>
                      {progress.reached?.name ?? ''}
                    </span>
                    {mayPromote && progress.reached && (
                      <Btn
                        size="xs"
                        variant="ghost"
                        data-promote
                        icon={<ArrowUpRightIcon className="size-3 rtl:-scale-x-100" />}
                        disabled={busy !== null}
                        aria-busy={moving || undefined}
                        onClick={(event) => {
                          pressed.current = event.currentTarget;
                          if (progress.reached) void promote(account, progress.reached);
                        }}
                      >
                        {moving ? 'Moving…' : 'Move up'}
                      </Btn>
                    )}
                  </Person>
                );
              })}
            </PeopleList>
          )}
          {close.length > 0 && (
            <PeopleList title="Closest to the next tier">
              {close.map(({ account, progress }) => (
                <Person key={String(account.id)} account={account} names={names}>
                  <div className="flex w-36 shrink-0 flex-col gap-0.5">
                    <Meter
                      value={progress.progress}
                      max={1}
                      height={4}
                      tone="good"
                      label={`${formatPercent(progress.progress * 100, 0)} of the way to ${progress.next?.name ?? ''}`}
                    />
                    <span className={cn(chromeText.xs, 'erp-num text-ink3')}>
                      {`${formatCount(progress.toGo)} to ${progress.next?.name ?? ''}`}
                    </span>
                  </div>
                </Person>
              ))}
            </PeopleList>
          )}
          <p className={cn(chromeText.xs, 'text-ink3')}>
            Measured by lifetime points earned. A higher tier earns more per purchase (×1.5 silver,
            ×2 gold, ×3 platinum by default).
          </p>
        </ErpStack>
      )}
    </ErpSection>
  );
}
