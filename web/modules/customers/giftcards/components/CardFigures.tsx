import { GiftIcon, HourglassIcon, WalletIcon } from 'lucide-react';
import { erpModulePath } from '@erp/erpPaths';
import { formatCount, formatMoney } from '@erp/kit/format';
import { useErpPrefsSlice } from '@erp/hooks/useErpPrefs';
import type { ErpResource } from '@erp-platform/api/useErpResource';
import { StatTile } from '@erp/components/charts/StatParts';
import { KpiStrip, KpiStripSkeleton, LoadFailed } from '@erp/components/CommerceBlocks';
import type { GiftCardFigures } from '../lib/giftCardsApi';

const cardsWord = (n: number) => `${formatCount(n)} ${n === 1 ? 'card' : 'cards'}`;

/** Which cards the owed sum covers, and what is left on expired cards (not owed). */
function owedHint(f: GiftCardFigures, currency: string | undefined): string {
  const on = `On ${formatCount(f.owedCards)} active ${f.owedCards === 1 ? 'card' : 'cards'} not yet expired`;
  if (f.expiredValue <= 0) return on;
  return `${on}; ${formatMoney(f.expiredValue, currency)} left on ${formatCount(f.expiredCards)} expired ${f.expiredCards === 1 ? 'card' : 'cards'} is not counted`;
}

/**
 * Expired balances: what has been taken to income (gift card breakage), and
 * what is still waiting on expired cards to be recognised.
 */
function expiredHint(f: GiftCardFigures, currency: string | undefined): string {
  const taken = f.recognizedCards > 0 ? `From ${cardsWord(f.recognizedCards)}` : 'Nothing yet';
  if (f.expiredValue <= 0) return `${taken}; no expired balance is waiting`;
  return `${taken}; ${formatMoney(f.expiredValue, currency)} on ${cardsWord(f.expiredCards)} still waits to be recognised`;
}

/**
 * The headline tiles: every card, the active ones, what is still owed,
 * this month's issues, and expired balances taken to income. A failed read is a quiet line that never takes focus,
 * above the last figures when there are any, and nothing while the viewer
 * hides the summary tiles.
 */
export function CardFigures({
  figures,
  currency,
}: {
  readonly figures: ErpResource<GiftCardFigures>;
  readonly currency: string | undefined;
}) {
  const showKpis = useErpPrefsSlice((p) => p.showKpis);
  const f = figures.data;
  const error = figures.error ?? figures.lastError;
  const failed =
    error && showKpis ? (
      <LoadFailed quiet what="gift card figures" error={error} onRetry={figures.reload} />
    ) : null;
  if (!f) return failed ?? <KpiStripSkeleton count={4} />;
  return (
    <>
      {failed}
      <KpiStrip label="Gift card figures" busy={figures.loading}>
        <StatTile label="Cards" value={formatCount(f.total)} icon={GiftIcon} />
        <StatTile
          label="Active"
          value={formatCount(f.active)}
          tone="good"
          to={`${erpModulePath('giftcards')}?status=ACTIVE`}
        />
        <StatTile
          label="Still owed"
          value={formatMoney(f.outstanding, currency)}
          hint={owedHint(f, currency)}
          icon={WalletIcon}
        />
        <StatTile label="Issued this month" value={formatCount(f.fresh)} />
        {f.expiredValue > 0 || f.recognizedValue > 0 ? (
          <StatTile
            label="Expired, taken to income"
            value={formatMoney(f.recognizedValue, currency)}
            hint={expiredHint(f, currency)}
            tone={f.expiredValue > 0 ? 'warn' : 'neutral'}
            icon={HourglassIcon}
          />
        ) : null}
      </KpiStrip>
    </>
  );
}
