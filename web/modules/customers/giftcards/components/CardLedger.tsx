import { Link } from 'react-router-dom';
import { ScrollTextIcon } from 'lucide-react';
import { chromeText, cn, focusRing, Skeleton } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import type { ErpRecord } from '@erp/kit/entity';
import { formatMoney } from '@erp/kit/format';
import {
  LoadFailed,
  StatusChip,
  LoadFailed as RefreshFailed,
} from '@erp/components/CommerceBlocks';
import { ErpGrid, ErpStack } from '@erp/components/PageKit';
import { Timestamp } from '@erp/components/Timestamp';
import {
  ledgerSummary,
  replacementOf,
  saleIdOf,
  signedAmount,
  transactionType,
} from '../lib/giftCards';
import { useCardLedger } from '../lib/giftCardsApi';

/** The newest entries listed in the sheet; the totals count every entry. */
const SHOWN = 50;
const LINK_CLS = cn(chromeText.xs, focusRing, 'rounded text-[var(--eh-ink)] hover:underline');

/** Where an entry came from: its sale, the other card of a replacement, or its note or source kind. */
function EntrySource({
  row,
  cards,
}: {
  readonly row: ErpRecord;
  readonly cards: Readonly<Record<string, string>>;
}) {
  const saleId = saleIdOf(row);
  if (saleId) {
    return (
      <Link
        to={`${erpModulePath('pos', 'sales')}?record=${encodeURIComponent(saleId)}`}
        className={LINK_CLS}
      >
        Open the sale
      </Link>
    );
  }
  const replacement = replacementOf(row);
  if (replacement) {
    const number = cards[replacement.cardId];
    const label = replacement.replacedBy
      ? number
        ? `Replaced by card ${number}`
        : 'Replaced by a new card'
      : number
        ? `Replaces card ${number}`
        : 'Replaces an earlier card';
    return (
      <Link
        to={`${erpModulePath('giftcards')}?record=${encodeURIComponent(replacement.cardId)}`}
        className={LINK_CLS}
      >
        {label}
      </Link>
    );
  }
  return (
    <span className={cn(chromeText.xs, 'block truncate text-ink3')}>
      {String(row['description'] ?? '') ||
        String(row['reference_type'] ?? '')
          .toLowerCase()
          .replace(/_/g, ' ')}
    </span>
  );
}

/**
 * One card's ledger in its sheet: what was put on, spent, refunded, voided,
 * and taken to income when it expired, over the card's whole life, and its
 * newest entries one by one.
 */
export function CardLedger({
  cardId,
  currency,
}: {
  readonly cardId: string;
  readonly currency: string | undefined;
}) {
  const ledger = useCardLedger(cardId);
  const rows = ledger.data?.rows ?? [];
  const cards = ledger.data?.cards ?? {};
  const summary = ledgerSummary(rows);
  const shown = rows.slice(0, SHOWN);
  const money = (value: number) => formatMoney(value, currency);
  return (
    <ErpStack as="section" tight aria-label="Card ledger">
      <h3 className={cn(chromeText.sm, 'flex items-center gap-1.5 font-semibold text-ink')}>
        <ScrollTextIcon aria-hidden="true" className="size-3.5 text-ink3" />
        Ledger
      </h3>
      {ledger.data && ledger.lastError && (
        <RefreshFailed
          quiet
          what="the latest entries"
          error={ledger.lastError}
          onRetry={ledger.reload}
        />
      )}
      {ledger.error && !ledger.data ? (
        <LoadFailed what="the card’s ledger" error={ledger.error} onRetry={ledger.reload} />
      ) : ledger.loading && !ledger.data ? (
        <Skeleton className="h-24 w-full" />
      ) : rows.length === 0 ? (
        <p className={cn(chromeText.xs, 'text-ink3')}>
          No entries yet. Issuing, topping up, and spending the card each add one.
        </p>
      ) : (
        <>
          <ErpGrid as="dl" min="7rem" label="Ledger totals">
            {(
              [
                ['Put on', summary.loaded],
                ['Spent', summary.redeemed],
                ['Refunded', summary.refunded],
                ['Voided', summary.voided],
                ...(summary.expired > 0
                  ? ([['Expired, taken to income', summary.expired]] as const)
                  : []),
              ] as const
            ).map(([label, value]) => (
              <div key={label} className="rounded border border-edge px-2 py-1.5">
                <dt className={cn(chromeText.xs, 'text-ink3')}>{label}</dt>
                <dd className={cn(chromeText.sm, 'm-0 font-medium text-ink tabular-nums')}>
                  {money(value)}
                </dd>
              </div>
            ))}
          </ErpGrid>
          <div className="overflow-x-auto rounded border border-edge">
            <table
              aria-label="Ledger entries"
              className={cn(chromeText.sm, 'w-full border-collapse')}
            >
              <thead className="bg-panel2">
                <tr className={cn(chromeText.xs, 'border-b border-edge text-ink3')}>
                  <th scope="col" className="px-2 py-1 text-start font-medium">
                    Entry
                  </th>
                  <th scope="col" className="erp-num px-2 py-1 font-medium">
                    Amount
                  </th>
                  <th scope="col" className="erp-num px-2 py-1 font-medium">
                    Balance<span className="sr-only"> after</span>
                  </th>
                </tr>
              </thead>
              <tbody className="divide-y divide-edge">
                {shown.map((row) => {
                  const amount = signedAmount(row);
                  return (
                    <tr key={String(row.id)}>
                      <td className="px-2 py-1.5">
                        <span className="flex flex-wrap items-center gap-x-2 gap-y-0.5">
                          <StatusChip option={transactionType(row['transaction_type'])} />
                          <span className="min-w-[6rem] flex-1">
                            <Timestamp
                              value={row['created_at']}
                              className={cn(chromeText.xs, 'block text-ink3')}
                            />
                            <EntrySource row={row} cards={cards} />
                          </span>
                        </span>
                      </td>
                      <td
                        className={cn(
                          'erp-num px-2 py-1.5 font-medium',
                          amount >= 0 ? 'text-good' : 'text-ink2',
                        )}
                      >
                        {`${amount >= 0 ? '+' : '−'}${money(Math.abs(amount))}`}
                      </td>
                      <td className={cn(chromeText.xs, 'erp-num px-2 py-1.5 text-ink3')}>
                        {money(Number(row['balance_after']) || 0)}
                      </td>
                    </tr>
                  );
                })}
              </tbody>
            </table>
          </div>
          {rows.length > shown.length && (
            <Link
              to={erpModulePath('giftcards', 'ledger')}
              className={cn(
                chromeText.xs,
                focusRing,
                'self-start rounded text-[var(--eh-ink)] hover:underline',
              )}
            >
              {`The newest ${SHOWN} of ${rows.length} entries are listed; older ones are in the full ledger`}
            </Link>
          )}
        </>
      )}
    </ErpStack>
  );
}
