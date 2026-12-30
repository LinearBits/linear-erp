import {
  ArrowRightIcon,
  Building2Icon,
  CheckCircle2Icon,
  CircleIcon,
  CircleHelpIcon,
  CompassIcon,
  DoorOpenIcon,
  LandmarkIcon,
  PackagePlusIcon,
  PartyPopperIcon,
  PuzzleIcon,
  SettingsIcon,
  ShoppingCartIcon,
  UserPlusIcon,
  WarehouseIcon,
  type LucideIcon,
} from 'lucide-react';
import { Btn, chromeText, cn, EmptyState, Meter, Skeleton } from '@linearbits/sdk/ui';
import { ERP_PATHS, erpModulePath } from '@erp/erpPaths';
import { countOf, formatCount, formatPercent } from '@erp/kit/format';
import { useScreenPref } from '@erp/hooks/useScreenPref';
import { useQueryParam } from '@erp/hooks/useQueryParam';
import { useErpConfiguration } from '@erp/hooks/useErpConfiguration';
import { ButtonLink } from '@erp/components/ButtonLink';
import { KpiStripSkeleton } from '@erp/components/CommerceBlocks';
import { ErpPage } from '@erp/components/ErpPage';
import { KpiRow, LoadFailed } from '@erp/components/HubParts';
import { ErpStack, ErpSwitch, ErpToolbar } from '@erp/components/PageKit';
import { Segments } from '@erp/components/Segments';
import { RefreshButton } from '@erp/components/RefreshButton';
import { StatTile } from '@erp/components/charts/StatParts';
import { companyProfilePath } from '../lib/common';
import type { ChecklistItem, StepId } from '../lib/gettingStarted';
import { useSetupChecklist } from '../hooks/useSetupChecklist';

const STEP_ICON: Record<StepId, LucideIcon> = {
  profile: Building2Icon,
  apps: PuzzleIcon,
  product: PackagePlusIcon,
  stock: WarehouseIcon,
  opening: DoorOpenIcon,
  customer: UserPlusIcon,
  accounts: LandmarkIcon,
  sale: ShoppingCartIcon,
  team: UserPlusIcon,
};

function stepPath(id: StepId, companyId: string | undefined, salePath: 'pos' | 'invoice'): string {
  switch (id) {
    case 'profile':
      return companyProfilePath(companyId);
    case 'apps':
      return erpModulePath('settings', 'apps');
    case 'product':
      return `${erpModulePath('catalog', 'products')}?new=1`;
    case 'stock':
      return `${erpModulePath('inventory', 'adjust')}?type=opening`;
    case 'opening':
      return erpModulePath('finance', 'opening-balances');
    case 'customer':
      return `${erpModulePath('customers', 'directory')}?new=1`;
    case 'accounts':
      return erpModulePath('settings', 'finance');
    case 'sale':
      return salePath === 'pos'
        ? erpModulePath('pos', 'sell')
        : `${erpModulePath('sales', 'compose')}?type=invoice`;
    case 'team':
      return erpModulePath('access', 'people');
  }
}

function StepRow({
  item,
  index,
  to,
  next,
  retry,
}: {
  readonly item: ChecklistItem;
  readonly index: number;
  readonly to: string | undefined;
  readonly next: boolean;
  readonly retry: (() => void) | undefined;
}) {
  const Icon = STEP_ICON[item.id];
  const done = item.done === true;
  const Status = done ? CheckCircle2Icon : item.done === null ? CircleHelpIcon : CircleIcon;
  return (
    <li
      className={cn(
        'flex flex-col gap-2 rounded-[var(--radius)] border p-[var(--erp-panel-pad,0.75rem)] sm:flex-row sm:items-center',
        next ? 'border-[var(--eh-line)] bg-[var(--eh-soft)]' : 'border-edge bg-panel',
      )}
    >
      <div className="flex min-w-0 flex-1 items-start gap-3">
        <span
          aria-hidden="true"
          className={cn(
            'grid size-9 shrink-0 place-items-center rounded-[var(--radius)]',
            done ? 'bg-goodbg text-good' : 'bg-[var(--eh-soft)] text-[var(--eh-ink)]',
          )}
        >
          <Icon className="size-4" />
        </span>
        <div className="min-w-0">
          <p
            className={cn(
              chromeText.sm,
              'flex items-center gap-1.5 font-medium',
              done ? 'text-ink3 line-through' : 'text-ink',
            )}
          >
            <span className="text-ink3 tabular-nums">{index + 1}.</span>
            {item.title}
          </p>
          <p className={cn(chromeText.xs, 'text-ink3')}>{item.description}</p>
          {item.optional && <span className={cn(chromeText.xs, 'text-ink3')}>Optional</span>}
        </div>
      </div>
      <div className="flex shrink-0 items-center gap-2 sm:justify-end">
        <span
          className={cn(
            chromeText.xs,
            'inline-flex items-center gap-1 font-medium',
            done ? 'text-good' : item.done === null ? 'text-ink3' : 'text-[var(--eh-ink)]',
          )}
        >
          <Status aria-hidden="true" className="size-3.5" />
          {done ? 'Done' : item.done === null ? 'Could not check' : 'To do'}
        </span>
        {retry && (
          <Btn variant="quiet" size="xs" aria-label={`Retry ${item.title}`} onClick={retry}>
            Retry
          </Btn>
        )}
        {!done && to && (
          <ButtonLink to={to} size="xs" variant={next ? 'primary' : 'ghost'} data-print="hide">
            {item.actionLabel}
            <ArrowRightIcon aria-hidden="true" className="size-3.5 rtl:-scale-x-100" />
          </ButtonLink>
        )}
      </div>
    </li>
  );
}

/**
 * Settings → Getting started (`/erp/settings/getting-started`): the first
 * steps to get the business ready, each ticked from real data and linked to
 * the screen that does it. The viewer may hide the steps already done.
 */
export default function GettingStartedPage() {
  const checklist = useSetupChecklist();
  const { canOpen } = useErpConfiguration();
  const { items, progress } = checklist;
  const [hideDone, setHideDone] = useScreenPref<boolean>('hideDone', false);
  const [filter, setFilter] = useQueryParam('steps', '', {
    allowed: ['essential', 'optional', 'unchecked'],
  });
  const nextItem = items.find((i) => i.id === progress.next);
  const allDone = checklist.ready && progress.total > 0 && progress.done === progress.total;
  const hiding = hideDone && !allDone && filter !== 'unchecked';
  const unchecked = items.filter((item) => item.done === null).length;
  const steps = items
    .map((item, index) => ({ item, index }))
    .filter(
      ({ item }) =>
        (!hiding || item.done !== true) &&
        (filter === 'essential'
          ? !item.optional
          : filter === 'optional'
            ? item.optional
            : filter === 'unchecked'
              ? item.done === null
              : true),
    );
  const nextPath = nextItem && stepPath(nextItem.id, checklist.companyId, checklist.salePath);

  return (
    <ErpPage
      size="default"
      icon={CompassIcon}
      eyebrow="Settings"
      title="Getting started"
      description="The first steps to get your business ready. Each ticks itself as soon as it is done."
      actions={
        <>
          <RefreshButton
            loading={checklist.loading}
            onClick={checklist.reload}
            updatedAt={checklist.updatedAt}
          />
          {canOpen?.('/erp/templates/packs') !== false && (
            <ButtonLink to="/erp/templates/packs" variant="ghost">
              Industry packs
            </ButtonLink>
          )}
          <ButtonLink to={ERP_PATHS.home} variant="ghost">
            Go to workspace home
          </ButtonLink>
        </>
      }
    >
      <ErpStack className="mx-auto w-full max-w-3xl">
        {checklist.error && !checklist.ready ? (
          <LoadFailed
            title="Could not check your progress"
            error={checklist.error}
            onRetry={checklist.reload}
          />
        ) : !checklist.ready ? (
          <>
            <KpiStripSkeleton count={3} />
            <ErpStack tight role="status" aria-label="Checking your progress">
              {Array.from({ length: 5 }, (_, i) => (
                <Skeleton key={i} className="h-14" />
              ))}
            </ErpStack>
          </>
        ) : (
          <>
            {checklist.error && (
              <LoadFailed
                title="Some steps could not be checked"
                error={checklist.error}
                onRetry={checklist.reload}
              />
            )}
            <KpiRow label="Set-up progress" busy={checklist.loading}>
              <StatTile
                label="Essential steps done"
                value={`${formatCount(progress.done)} of ${formatCount(progress.total)}`}
                tone={allDone ? 'good' : 'neutral'}
              />
              <StatTile
                label="Progress"
                value={formatPercent(progress.percent, 0)}
                hint={
                  allDone
                    ? 'All done'
                    : unchecked
                      ? `${countOf(unchecked, 'step')} unchecked`
                      : 'Keep going'
                }
              />
              <StatTile
                label="Next"
                value={nextItem?.title ?? (allDone ? 'Nothing left' : 'Check progress')}
                hint={nextItem?.actionLabel}
                {...(nextPath && canOpen?.(nextPath) !== false ? { to: nextPath } : {})}
                className="col-span-2 sm:col-span-1"
              />
            </KpiRow>
            <ErpToolbar
              label="Steps"
              start={
                <Meter
                  value={progress.done}
                  max={Math.max(progress.total, 1)}
                  tone="accent"
                  height={6}
                  label={`${formatCount(progress.done)} of ${countOf(progress.total, 'step')} done`}
                  className="min-w-0 flex-1"
                />
              }
              end={
                progress.done > 0 &&
                !allDone && (
                  <ErpSwitch
                    label="Hide finished steps"
                    checked={hideDone}
                    onChange={setHideDone}
                  />
                )
              }
            />
            {items.length > 0 && (
              <ErpToolbar
                label="Filter steps"
                start={
                  <Segments
                    label="Show steps"
                    value={filter}
                    options={[
                      { value: '', label: 'All' },
                      { value: 'essential', label: 'Essential' },
                      { value: 'optional', label: 'Optional' },
                      { value: 'unchecked', label: 'Unchecked', count: unchecked },
                    ]}
                    onChange={setFilter}
                  />
                }
              />
            )}
            {allDone && (
              <div
                className="flex items-center gap-3 rounded-[var(--radius)] border border-good/40 bg-goodbg px-3 py-2"
                role="status"
              >
                <PartyPopperIcon aria-hidden="true" className="size-5 text-good" />
                <p className={cn(chromeText.sm, 'text-ink')}>
                  Your essential setup steps are complete.
                </p>
              </div>
            )}
            {items.length === 0 ? (
              <EmptyState
                icon={<CompassIcon />}
                title="There are no set-up steps for your role"
                hint="An owner or admin sets up the business."
                action={
                  <ButtonLink
                    to={erpModulePath('settings')}
                    icon={<SettingsIcon className="size-3.5" />}
                  >
                    Open the settings overview
                  </ButtonLink>
                }
              />
            ) : steps.length === 0 ? (
              <EmptyState
                title="No steps match these filters"
                action={
                  <Btn
                    variant="quiet"
                    onClick={() => {
                      setFilter(null);
                      setHideDone(false);
                    }}
                  >
                    Show all steps
                  </Btn>
                }
              />
            ) : (
              <ErpStack as="ol" tight aria-label="Set-up steps">
                {steps.map(({ item, index }) => {
                  const path = stepPath(item.id, checklist.companyId, checklist.salePath);
                  return (
                    <StepRow
                      key={item.id}
                      item={item}
                      index={index}
                      to={canOpen?.(path) === false ? undefined : path}
                      retry={
                        checklist.canRetry(item.id) ? () => checklist.retryStep(item.id) : undefined
                      }
                      next={item.id === progress.next}
                    />
                  );
                })}
              </ErpStack>
            )}
          </>
        )}
      </ErpStack>
    </ErpPage>
  );
}
