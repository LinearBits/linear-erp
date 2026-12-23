import { useState } from 'react';
import { Btn, chromeText, cn, EmptyState } from '@linearbits/sdk/ui';
import { UsersIcon } from 'lucide-react';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { LoadFailed } from '@erp/components/HubParts';
import { Sheet } from '@erp/components/Sheet';
import { DOUBLES_KEY, fetchDoubles, sharedBy } from '../lib/merge';
import { RowsSkeleton } from './ListParts';
import { CardFacts, MergeSheet } from './MergeSheet';

/** Customers that look like the same one, each pair a click away from one card. */
export function DoublesSheet({ onClose }: { readonly onClose: () => void }) {
  const [pair, setPair] = useState<readonly [string, string] | null>(null);
  const doubles = useErpResource(DOUBLES_KEY, fetchDoubles);
  const groups = doubles.data;

  if (pair) {
    return (
      <MergeSheet
        first={pair[0]}
        second={pair[1]}
        onClose={() => setPair(null)}
        onMerged={() => {
          setPair(null);
          doubles.reload();
        }}
      />
    );
  }
  return (
    <Sheet open onClose={onClose} title="Customers added twice">
      {doubles.error ? (
        <LoadFailed
          bare
          title="Could not look for customers added twice."
          error={doubles.error}
          onRetry={doubles.reload}
        />
      ) : !groups ? (
        <RowsSkeleton count={4} rowClassName="h-16" label="Looking for customers added twice" />
      ) : groups.length === 0 ? (
        <EmptyState
          icon={<UsersIcon />}
          title="Nobody is on two cards"
          hint="No two customers share a phone number, an email address, a tax number or a name."
        />
      ) : (
        <ul className="m-0 flex list-none flex-col gap-3 p-0" aria-label="Customers added twice">
          {groups.map((group) => {
            const [first] = group.customers;
            return (
              <li
                key={group.customers.map((c) => c.id).join(' ')}
                className="flex flex-col gap-2 rounded-[var(--radius)] border border-edge p-3"
              >
                <span className={cn(chromeText.xs, 'text-ink3')}>{sharedBy(group.by)}</span>
                {group.customers.map((card, i) => (
                  <div key={card.id} className="flex items-start justify-between gap-2">
                    <CardFacts card={card} />
                    {i > 0 && first && (
                      <Btn
                        size="xs"
                        aria-label={`Merge ${card.full_name ?? 'this customer'} with ${first.full_name ?? 'the first'}`}
                        onClick={() => setPair([first.id, card.id])}
                      >
                        Merge
                      </Btn>
                    )}
                  </div>
                ))}
              </li>
            );
          })}
        </ul>
      )}
    </Sheet>
  );
}
