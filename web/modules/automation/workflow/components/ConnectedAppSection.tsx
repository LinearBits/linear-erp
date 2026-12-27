import { useId, useState } from 'react';
import { Btn, chromeText, cn } from '@linearbits/sdk/ui';
import { countOf } from '@erp/kit/format';
import { isKindOfRecord, type FoundApp } from '../lib/connections';
import type { ConnectionsView } from './ConnectedRecordDetails';
import { ConnectedRecordItem } from './ConnectedRecordItem';

/** One app: the records something acts on, and on request all the others. */
export function ConnectedAppSection({
  found: { app, records },
  whole,
  view,
  opened,
  linked,
  heading: Heading = 'h2',
  onToggle,
}: {
  readonly found: FoundApp;
  /** Shows every record: those a search found, or those of the one app that was chosen. */
  readonly whole: boolean;
  readonly view: ConnectionsView;
  readonly opened: ReadonlySet<string>;
  readonly linked: string;
  readonly heading?: 'h2' | 'h3' | undefined;
  readonly onToggle: (id: string) => void;
}) {
  const headingId = useId();
  const [all, setAll] = useState(false);
  const shown =
    whole || all
      ? records
      : records.filter(({ record }, index) => index < app.used || opened.has(record.id));
  const rest = records.slice(app.used);
  const kinds = rest.filter(({ record }) => isKindOfRecord(record)).length;
  const label = all
    ? 'Show only what is in use'
    : kinds > 0
      ? `Show ${countOf(kinds, app.used > 0 ? 'more record' : 'record')}`
      : 'Show other events and actions';
  return (
    <section aria-labelledby={headingId} className="flex flex-col gap-2">
      <div className="flex flex-wrap items-center justify-between gap-x-3 gap-y-1">
        <Heading id={headingId} className={cn(chromeText.sm, 'm-0 font-semibold text-ink')}>
          {app.title}
        </Heading>
        {!whole && rest.length > 0 && (
          <Btn
            size="xs"
            variant="ghost"
            aria-expanded={all}
            aria-label={`${label} in ${app.title}`}
            onClick={() => setAll(!all)}
          >
            {label}
          </Btn>
        )}
      </div>
      {shown.length > 0 && (
        <ul
          aria-label={`What acts in ${app.title}`}
          className="m-0 list-none divide-y divide-edge rounded-[var(--radius)] border border-edge bg-panel p-0"
        >
          {shown.map((item) => (
            <ConnectedRecordItem
              key={item.record.id}
              item={item}
              view={view}
              open={opened.has(item.record.id)}
              linked={item.record.id === linked}
              onToggle={() => onToggle(item.record.id)}
            />
          ))}
        </ul>
      )}
    </section>
  );
}
