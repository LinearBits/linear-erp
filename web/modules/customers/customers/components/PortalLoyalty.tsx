import { useRef, useState } from 'react';
import { GiftIcon, SparklesIcon } from 'lucide-react';
import { Btn, Chip, chromeText, cn, Skeleton, useToast } from '@linearbits/sdk/ui';
import { pickRecordLabel, type ErpRecord } from '@erp/kit/entity';
import { countOf } from '@erp/kit/format';
import { createRetryKey } from '@erp/kit/retryKey';
import { callErpFunction, type EntityPage } from '@erp-platform/api/client';
import { invalidateErpResources, type ErpResource } from '@erp-platform/api/useErpResource';
import { useErpCan } from '@erp/hooks/useErpSession';
import type { DataTableColumn } from '@erp/components/DataTable';
import { ErpColumns, ErpSection } from '@erp/components/PageKit';
import { ConfirmDialog } from '@erp/components/Sheet';
import { LoadFailed } from '@erp/components/HubParts';
import { num, type LoyaltyBalance } from '../lib/customer360';
import { PortalTable } from './PortalTable';

function tierBadgeTone(tier: string): 'muted' | 'warn' | 'accent' | 'good' {
  const lower = tier.toLowerCase();
  if (lower.includes('platinum')) return 'accent';
  if (lower.includes('gold')) return 'warn';
  if (lower.includes('silver')) return 'good';
  return 'muted';
}

const NO_POINTS_PERMISSION =
  'Spending a customer’s points needs permission to edit loyalty points.';

const REWARD_EXPIRED = 'This reward has passed its expiry date.';

/** The server refuses a reward once its `expires_at` has passed, whatever its status still says. */
function rewardExpired(reward: ErpRecord): boolean {
  const raw = reward['expires_at'];
  if (typeof raw !== 'string' || !raw.trim()) return false;
  const at = Date.parse(raw);
  return Number.isFinite(at) && Date.now() >= at;
}

/** The portal's loyalty tab: the points balance and the rewards it can buy. */
export function PortalLoyalty({
  customerId,
  loyalty,
  rewards,
}: {
  readonly customerId: string;
  readonly loyalty: ErpResource<LoyaltyBalance | null>;
  readonly rewards: ErpResource<EntityPage>;
}) {
  const can = useErpCan();
  const toast = useToast();
  const [redeemingId, setRedeemingId] = useState<string | null>(null);
  const [pending, setPending] = useState<ErpRecord | null>(null);
  const redeemingRef = useRef(false);
  const retry = useRef(createRetryKey());
  const balance = loyalty.data?.points ?? 0;
  const tier = loyalty.data?.tier || 'Bronze';

  const redeem = async (reward: ErpRecord) => {
    if (redeemingRef.current) return;
    redeemingRef.current = true;
    const id = String(reward.id);
    const cost = num(reward['points_cost']);
    const payload = { id, customer_id: customerId };
    setRedeemingId(id);
    try {
      await callErpFunction('redeemReward', payload, undefined, {
        idempotencyKey: retry.current.keyFor(JSON.stringify(payload)),
      });
      retry.current.settle();
      toast.push(`Redeemed ${pickRecordLabel(reward)} (${countOf(cost, 'pt', 'pts')}).`, 'success');
      invalidateErpResources('entity:LoyaltyReward:');
      loyalty.reload();
      rewards.reload();
      setPending(null);
    } catch (err) {
      retry.current.settle(err);
      toast.push(err instanceof Error ? err.message : 'Could not redeem reward.', 'error');
    } finally {
      redeemingRef.current = false;
      setRedeemingId(null);
    }
  };

  const columns: DataTableColumn<ErpRecord>[] = [
    {
      key: 'name',
      header: 'Reward',
      render: (r) => <span className="font-medium text-ink">{pickRecordLabel(r)}</span>,
    },
    {
      key: 'points_cost',
      header: 'Points',
      align: 'right',
      sortable: true,
      render: (r) => <span className="erp-num">{countOf(num(r['points_cost']), 'pt', 'pts')}</span>,
    },
  ];
  // redeemReward needs loyaltyreward:edit; a reward that costs points also
  // spends them, which needs loyalty:edit.
  const maySpendPoints = can('loyalty:edit');
  if (can('loyaltyreward:edit')) {
    columns.push({
      key: 'actions',
      header: 'Actions',
      headerHidden: true,
      align: 'right',
      render: (r) => {
        const id = String(r.id);
        const cost = num(r['points_cost']);
        const affordable = cost >= 0 && balance >= cost;
        const permitted = cost <= 0 || maySpendPoints;
        const expired = rewardExpired(r);
        return (
          <Btn
            size="xs"
            variant="quiet"
            aria-label={`Redeem ${pickRecordLabel(r)}`}
            title={expired ? REWARD_EXPIRED : permitted ? undefined : NO_POINTS_PERMISSION}
            disabled={expired || !affordable || !permitted || redeemingId !== null}
            onClick={() => setPending(r)}
          >
            {redeemingId === id ? 'Redeeming…' : 'Redeem'}
          </Btn>
        );
      },
    });
  }
  const pendingCost = pending ? num(pending['points_cost']) : 0;

  return (
    <>
      <ErpColumns template="minmax(0, 1fr) minmax(0, 1.4fr)">
        <ErpSection
          id="loyalty-balance"
          title="Loyalty balance"
          icon={SparklesIcon}
          padded
          resetKeys={[customerId]}
        >
          {loyalty.error ? (
            <LoadFailed
              bare
              title="Could not load the points balance."
              error={loyalty.error}
              onRetry={loyalty.reload}
            />
          ) : loyalty.loading && loyalty.data === undefined ? (
            <Skeleton className="h-16 w-full" />
          ) : (
            <>
              <div className="flex flex-wrap items-center justify-between gap-[var(--erp-gap,0.75rem)]">
                <div>
                  <p className="erp-num text-start text-2xl font-bold text-ink">
                    {countOf(balance, 'pt', 'pts')}
                  </p>
                  <p className={cn(chromeText.xs, 'text-ink3')}>Available to redeem</p>
                </div>
                <Chip tone={tierBadgeTone(tier)} icon={<SparklesIcon className="size-3" />}>
                  {tier}
                </Chip>
              </div>
              <p className={cn(chromeText.sm, 'mt-2 text-ink2')}>
                Points accrue automatically on completed till sales.
              </p>
            </>
          )}
        </ErpSection>

        <PortalTable
          title="Available rewards"
          label="Loyalty rewards"
          resource={rewards}
          columns={columns}
          empty={{ icon: <GiftIcon />, title: 'No loyalty rewards configured' }}
          collapsible
        />
      </ErpColumns>

      <ConfirmDialog
        open={pending !== null}
        title={pending ? `Redeem ${pickRecordLabel(pending)}?` : 'Redeem this reward?'}
        body={`Takes ${countOf(pendingCost, 'point')} from a balance of ${countOf(balance, 'point')}.`}
        confirmLabel="Redeem"
        busyLabel="Redeeming…"
        tone="primary"
        busy={redeemingId !== null}
        onConfirm={() => {
          if (pending) void redeem(pending);
        }}
        onClose={() => setPending(null)}
      />
    </>
  );
}
