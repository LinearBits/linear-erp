import { useEffect, useId, useRef } from 'react';
import { ChevronRightIcon } from 'lucide-react';
import { chromeText, cn, focusRing } from '@linearbits/sdk/ui';
import { isOwnRule } from '@erp/components/automationIndex';
import { countOf } from '@erp/kit/format';
import type { ConnectedRecord, FoundRecord } from '../lib/connections';
import { ConnectedRecordDetails, type ConnectionsView } from './ConnectedRecordDetails';

/** "2 rules of your own · 1 built-in rule · 1 workflow · 1 off" */
function summaryOf(record: ConnectedRecord, switchedOff: readonly string[] | undefined): string {
  const places = [...record.moments, ...record.actions];
  const rules = [...places.flatMap((place) => place.rules), ...record.rules];
  const workflows = [...places.flatMap((place) => place.workflows), ...record.workflows];
  const own = rules.filter(isOwnRule);
  const off =
    own.filter((rule) => !rule.published).length +
    rules.filter((rule) => switchedOff?.includes(rule.key)).length +
    workflows.filter((workflow) => !workflow.enabled).length +
    record.chains.filter((chain) => !chain.active).length;
  return [
    own.length > 0 && countOf(own.length, 'rule of your own', 'rules of your own'),
    rules.length > own.length && countOf(rules.length - own.length, 'built-in rule'),
    workflows.length > 0 && countOf(workflows.length, 'workflow'),
    record.chains.length > 0 && countOf(record.chains.length, 'approval chain'),
    off > 0 && `${off} off`,
  ]
    .filter(Boolean)
    .join(' · ');
}

const FOUND_SHOWN = 3;

/** One kind of record: how much acts on it, and, opened, what acts when. */
export function ConnectedRecordItem({
  item: { record, found },
  view,
  open,
  linked,
  onToggle,
}: {
  readonly item: FoundRecord;
  readonly view: ConnectionsView;
  readonly open: boolean;
  /** The address asked for this one: it is brought into view. */
  readonly linked: boolean;
  readonly onToggle: () => void;
}) {
  const panelId = useId();
  const ref = useRef<HTMLLIElement>(null);
  useEffect(() => {
    if (linked) ref.current?.scrollIntoView?.({ block: 'start' });
  }, [linked]);
  const more = found.length - FOUND_SHOWN;
  return (
    <li ref={ref} className="scroll-mt-[calc(var(--erp-sticky-offset,0px)+0.75rem)]">
      <button
        type="button"
        tabIndex={0}
        aria-expanded={open}
        aria-controls={open ? panelId : undefined}
        onClick={onToggle}
        className={cn(
          focusRing,
          'flex min-h-10 w-full flex-wrap items-center gap-x-3 gap-y-0.5 rounded-[var(--radius)] px-3 py-2 text-start transition-colors hover:bg-panel2/50 motion-reduce:transition-none pointer-coarse:min-h-11',
        )}
      >
        <span className="flex min-w-0 flex-1 basis-40 items-center gap-2">
          <ChevronRightIcon
            aria-hidden="true"
            className={cn(
              'size-3.5 shrink-0 text-ink3 transition-transform motion-reduce:transition-none',
              open ? 'rotate-90' : 'rtl:-scale-x-100',
            )}
          />
          <span className={cn(chromeText.sm, 'min-w-0 font-medium wrap-anywhere text-ink')}>
            {record.title}
          </span>
        </span>
        <span className={cn(chromeText.xs, 'ps-5.5 text-ink3 sm:ps-0')}>
          {summaryOf(record, view.switchedOff)}
        </span>
        {found.length > 0 && !open && (
          <span className={cn(chromeText.xs, 'basis-full ps-5.5 text-ink2')}>
            {found.slice(0, FOUND_SHOWN).join(' · ')}
            {more > 0 && ` · ${more} more`}
          </span>
        )}
      </button>
      {open && (
        <div id={panelId} role="region" aria-label={record.title} className="px-3 pt-1 pb-4">
          <ConnectedRecordDetails record={record} view={view} />
        </div>
      )}
    </li>
  );
}
