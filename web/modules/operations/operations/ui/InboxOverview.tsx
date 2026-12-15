import { useId } from 'react';
import { chromeText, cn } from '@linearbits/sdk/ui';
import { ErpStack } from '@erp/components/PageKit';
import { StatusMix } from '@erp/components/charts/StatusMix';
import type { KindMixPart } from '../lib/approvalInbox';

const KEYS: readonly { keys: string; does: string; decides?: true }[] = [
  { keys: 'j / k', does: 'Move between requests' },
  { keys: 'a', does: 'Approve', decides: true },
  { keys: 'r', does: 'Reject, with a reason', decides: true },
  { keys: 'o', does: 'Open the record' },
];

/**
 * The inbox's side panel: what waits, by kind, and the keys that work the
 * list (approve and reject only for whoever may decide here).
 */
export function InboxOverview({
  mix,
  canDecide,
}: {
  readonly mix: readonly KindMixPart[] | null;
  readonly canDecide: boolean;
}) {
  const keysId = useId();
  const keys = canDecide ? KEYS : KEYS.filter((k) => !k.decides);
  return (
    <ErpStack tight className="p-[var(--erp-panel-pad,0.75rem)]">
      {mix && mix.length > 1 && <StatusMix parts={mix} label="Waiting by kind" />}
      <section aria-labelledby={keysId}>
        <h3
          id={keysId}
          className={cn(chromeText.xs, 'm-0 mb-1.5 font-semibold text-ink3 uppercase')}
        >
          Keys
        </h3>
        <dl className={cn(chromeText.xs, 'm-0 grid grid-cols-[auto_1fr] gap-x-3 gap-y-1')}>
          {keys.map((k) => (
            <div key={k.keys} className="contents">
              <dt>
                <kbd className="rounded border border-edge bg-panel2 px-1.5 font-mono text-ink">
                  {k.keys}
                </kbd>
              </dt>
              <dd className="m-0 text-ink2">{k.does}</dd>
            </div>
          ))}
        </dl>
      </section>
    </ErpStack>
  );
}
