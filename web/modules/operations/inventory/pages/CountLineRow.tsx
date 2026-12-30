import { memo, type KeyboardEvent } from 'react';
import { EqualIcon, ListPlusIcon, XIcon } from 'lucide-react';
import { Btn, Chip, chromeText, cn } from '@linearbits/sdk/ui';
import { formatQuantity } from '@erp/kit/format';
import { BinNote } from '@erp/components/BinNote';
import { Timestamp } from '@erp/components/Timestamp';
import { CELL } from '../components/links';
import { addedTogether, type Draft, type SheetLine } from '../lib/countSession';
import type { PackCount } from '../lib/countPacks';
import { canMatchBooks, parseCounted, variance } from '../lib/countSheet';
import type { LineInfo } from '../lib/countSheetLoad';
import { CountCell } from './CountCell';

export interface LineActions {
  readonly onEntry: (key: string, value: string) => void;
  readonly onPacks: (key: string, packs: PackCount) => void;
  readonly onSame: (key: string) => void;
  readonly onUnits: (key: string) => void;
  /** Takes back what was typed: another person's count stands. */
  readonly onKeepTheirs: (key: string) => void;
  /** This person's count replaces the other's. */
  readonly onUseMine: (key: string) => void;
  readonly onAddBoth: (key: string) => void;
  /** Takes an item a counter added off the sheet. */
  readonly onRemove: (key: string) => void;
  readonly onKeyDown: (event: KeyboardEvent<HTMLInputElement>, key: string) => void;
  readonly registerInput: (key: string, el: HTMLInputElement | HTMLButtonElement | null) => void;
}

function DiffCell({ expected, raw }: { readonly expected: number; readonly raw: string }) {
  const value = parseCounted(raw);
  if (value === undefined) return <span className="text-ink3">—</span>;
  if (value === null) return <span className="text-bad">Not a quantity</span>;
  const diff = variance(expected, value);
  if (diff === 0) return <span className="text-good">Matches</span>;
  return (
    <span className={cn('font-semibold', diff > 0 ? 'text-warn' : 'text-bad')}>
      {`${diff > 0 ? '+' : '−'}${formatQuantity(Math.abs(diff))}`}
    </span>
  );
}

/** What the counter has to decide about a line that was not saved. */
function LineTrouble({
  line,
  draft,
  by,
  label,
  span,
  actions,
}: {
  readonly line: SheetLine;
  readonly draft: Draft;
  readonly by: string;
  readonly label: string;
  readonly span: number;
  readonly actions: LineActions;
}) {
  const theirs = line.stored?.quantity;
  const both = draft.state === 'changed' ? addedTogether(line, draft) : null;
  return (
    <tr className="border-b border-edge last:border-b-0">
      <td colSpan={span} className="px-[var(--erp-cell-x,0.625rem)] pb-2">
        <div role="alert" className={cn(chromeText.xs, 'flex flex-wrap items-center gap-2')}>
          {draft.state === 'refused' ? (
            <span className="text-bad">{draft.message || 'This count was not saved.'}</span>
          ) : (
            <>
              <span className="text-warn">
                {theirs === undefined
                  ? `${by} took the count off ${label}. Yours is not saved.`
                  : `${by} counted ${formatQuantity(theirs)} here meanwhile. Your ${draft.raw || 'change'} is not saved.`}
              </span>
              <Btn variant="ghost" size="xs" onClick={() => actions.onKeepTheirs(line.key)}>
                {theirs === undefined
                  ? 'Leave it uncounted'
                  : `Keep ${by}’s ${formatQuantity(theirs)}`}
              </Btn>
              <Btn variant="ghost" size="xs" onClick={() => actions.onUseMine(line.key)}>
                {draft.raw ? `Use ${draft.raw}` : 'Use mine'}
              </Btn>
              {both && (
                <Btn variant="ghost" size="xs" onClick={() => actions.onAddBoth(line.key)}>
                  {`Two shelves: ${both.raw} together`}
                </Btn>
              )}
            </>
          )}
        </div>
      </td>
    </tr>
  );
}

/** One line of the sheet: the item, what the books say, the count, and the difference. */
export const CountLineRow = memo(function CountLineRow({
  line,
  item,
  raw,
  packs,
  draft,
  by,
  mine,
  flash,
  blind,
  closed,
  actions,
}: {
  readonly line: SheetLine;
  readonly item: LineInfo;
  readonly raw: string;
  readonly packs: PackCount | undefined;
  readonly draft: Draft | undefined;
  /** Who counted it, '' when that is not known. */
  readonly by: string;
  readonly mine: boolean;
  readonly flash: boolean;
  readonly blind: boolean;
  /** The count is not being counted any more. */
  readonly closed: boolean;
  readonly actions: LineActions;
}) {
  const label = `${item.name}${item.variant ? ` ${item.variant}` : ''}`;
  const troubled = draft?.state === 'changed' || draft?.state === 'refused';
  const units = parseCounted(raw);
  return (
    <>
      <tr
        className={cn(
          'transition-colors motion-reduce:transition-none',
          !troubled && 'border-b border-edge last:border-b-0',
          flash && 'bg-[var(--eh-soft,var(--surface-2))]',
        )}
      >
        <th scope="row" className={cn(CELL, 'text-start font-normal')}>
          <span className={cn(chromeText.sm, 'block truncate text-ink')}>
            {item.name}
            {item.variant && <span className="text-ink3">{` · ${item.variant}`}</span>}
          </span>
          {item.sku && (
            <span className={cn(chromeText.xs, 'block font-mono text-ink3')}>{item.sku}</span>
          )}
          <BinNote bin={item.bin} className="block" />
          {line.added && (
            <span className="mt-0.5 inline-flex items-center gap-1">
              <Chip tone="accent" icon={null}>
                Found, not expected here
              </Chip>
              {!closed && (
                <Btn
                  variant="quiet"
                  size="xs"
                  aria-label={`Take ${label} off the count`}
                  title="Take it off the count"
                  icon={<XIcon className="size-3" />}
                  onClick={() => actions.onRemove(line.key)}
                />
              )}
            </span>
          )}
        </th>
        {!blind && (
          <td className={cn(chromeText.sm, CELL, 'erp-num text-ink2')}>
            {formatQuantity(line.expected)}
            {item.unit && <span className="text-ink3">{` ${item.unit}`}</span>}
          </td>
        )}
        <td className="px-[var(--erp-cell-x,0.625rem)] py-1 text-end">
          {line.tracked ? (
            <Btn
              ref={(el) => actions.registerInput(line.key, el)}
              variant="ghost"
              size="sm"
              disabled={closed}
              aria-label={`${line.tracked === 'serial' ? 'Serial numbers' : 'Batches'} of ${label}`}
              icon={<ListPlusIcon className="size-3.5" />}
              onClick={() => actions.onUnits(line.key)}
            >
              {typeof units === 'number'
                ? formatQuantity(units)
                : line.tracked === 'serial'
                  ? 'Serial numbers'
                  : 'Batches'}
            </Btn>
          ) : (
            <CountCell
              label={label}
              own={item.unit}
              raw={raw}
              units={item.packs}
              packs={packs}
              disabled={closed}
              inputRef={(el) => actions.registerInput(line.key, el)}
              onEntry={(value) => actions.onEntry(line.key, value)}
              onPacks={(next) => actions.onPacks(line.key, next)}
              onKeyDown={(e) => actions.onKeyDown(e, line.key)}
            />
          )}
          {line.stored && !draft && !mine && (
            <span className={cn(chromeText.xs, 'block text-ink3')}>
              {by || 'Counted'} <Timestamp value={line.stored.at} />
            </span>
          )}
        </td>
        {!blind && (
          <>
            <td className={cn(chromeText.sm, CELL, 'erp-num')}>
              <DiffCell expected={line.expected} raw={raw} />
            </td>
            <td className="px-2 py-1 text-center">
              {!line.tracked && (
                <Btn
                  variant="quiet"
                  size="xs"
                  aria-label={`${item.name}: same as the books`}
                  title="Same as the books"
                  icon={<EqualIcon className="size-3.5" />}
                  disabled={closed || !canMatchBooks(line)}
                  onClick={() => actions.onSame(line.key)}
                />
              )}
            </td>
          </>
        )}
      </tr>
      {troubled && draft && (
        <LineTrouble
          line={line}
          draft={draft}
          by={by || 'Somebody else'}
          label={label}
          span={blind ? 2 : 5}
          actions={actions}
        />
      )}
    </>
  );
});
