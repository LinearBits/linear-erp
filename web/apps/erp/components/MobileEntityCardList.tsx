import { useEffect, useState } from 'react';
import { MoreVerticalIcon } from 'lucide-react';
import { chromeText, cn, focusRing, RADIUS_CTRL, Skeleton } from '@linearbits/sdk/ui';
import {
  recordStatus,
  titleFieldOf,
  type ErpEntityField,
  type ErpEntitySurface,
  type ErpRecord,
  type ErpTone,
} from '@erp/kit/entity';
import { ArchivedBadge, getRecordInactiveState } from './ArchivedRibbon';
import { FieldValue, type FieldValueContext } from './FieldValue';
import { TONE_RULE } from './ToneDot';

const NARROW_QUERY = '(max-width: 639px)';

/**
 * Returns true on narrow/phone viewports (`< 640px`). Defaults safely to
 * `false` in SSR and happy-dom unless the media query explicitly matches.
 */
export function useIsNarrowViewport(): boolean {
  const [narrow, setNarrow] = useState<boolean>(() =>
    typeof window !== 'undefined' && typeof window.matchMedia === 'function'
      ? window.matchMedia(NARROW_QUERY).matches
      : false,
  );
  useEffect(() => {
    if (typeof window === 'undefined' || typeof window.matchMedia !== 'function') return undefined;
    const mq = window.matchMedia(NARROW_QUERY);
    setNarrow(mq.matches);
    const onChange = (event: MediaQueryListEvent) => setNarrow(event.matches);
    mq.addEventListener?.('change', onChange);
    return () => mq.removeEventListener?.('change', onChange);
  }, []);
  return narrow;
}

const MAX_META_FIELDS = 4;

/**
 * Responsive stacked entity card list for phone viewports and explicit Cards
 * layout (ported from archived linear-erp `MobileEntityCard`). Uses status tone
 * start stripes, tabular numerals, touch-sized controls, and an always-visible
 * actions trigger.
 */
export function MobileEntityCardList({
  surface,
  rows,
  shownFields,
  loading,
  context,
  mayBulk,
  selected,
  recordTitle,
  onToggleRow,
  onOpenDetail,
  onRowContextMenu,
}: {
  readonly surface: ErpEntitySurface;
  readonly rows: readonly ErpRecord[];
  readonly shownFields: readonly ErpEntityField[];
  readonly loading: boolean;
  readonly context: FieldValueContext;
  readonly mayBulk: boolean;
  readonly selected: ReadonlySet<string>;
  readonly recordTitle: (record: ErpRecord) => string;
  readonly onToggleRow: (key: string, index: number, range: boolean) => void;
  readonly onOpenDetail: (record: ErpRecord) => void;
  readonly onRowContextMenu?: ((record: ErpRecord, x: number, y: number) => void) | undefined;
}) {
  const statusKey = surface.statusField ?? 'status';
  const statusField = surface.fields.find((f) => f.key === statusKey);
  const titleKey = titleFieldOf(surface);
  const metaFields = shownFields
    .filter((f) => f.key !== titleKey && f.key !== statusKey)
    .slice(0, MAX_META_FIELDS);

  if (loading && rows.length === 0) {
    return (
      <div className="grid gap-2 sm:grid-cols-2 lg:grid-cols-3" aria-busy="true">
        {Array.from({ length: 6 }).map((_, i) => (
          <Skeleton key={i} className="erp-skeleton-shimmer h-28 w-full rounded-[var(--radius)]" />
        ))}
      </div>
    );
  }

  return (
    <ul
      role="list"
      aria-label={`${surface.title} cards`}
      className="grid gap-2 sm:grid-cols-2 lg:grid-cols-3"
    >
      {rows.map((record, index) => {
        const key = String(record.id ?? index);
        const ticked = selected.has(key);
        const statusVal = recordStatus(surface, record);
        const statusOpt = statusField?.options?.find((o) => o.value.toLowerCase() === statusVal);
        const tone: ErpTone = statusOpt?.tone ?? 'neutral';
        const inactive = getRecordInactiveState(record, statusKey);
        const title = recordTitle(record);

        return (
          <li
            key={key}
            data-row-key={key}
            onContextMenu={
              onRowContextMenu
                ? (event) => {
                    event.preventDefault();
                    onRowContextMenu(record, event.clientX, event.clientY);
                  }
                : undefined
            }
            className={cn(
              'erp-card-rich flex h-full flex-col gap-1 rounded-[var(--erp-card-radius)] border border-s-[3px] border-edge bg-panel p-[var(--erp-panel-pad)]',
              TONE_RULE[tone],
              ticked && 'bg-[var(--eh-soft)]',
            )}
          >
            <div className="flex items-start gap-2">
              {mayBulk && (
                <input
                  type="checkbox"
                  aria-label={`Select ${title}`}
                  checked={ticked}
                  onChange={(e) =>
                    onToggleRow(key, index, (e.nativeEvent as MouseEvent).shiftKey === true)
                  }
                  className="erp-check mt-1 shrink-0 accent-[var(--eh)]"
                />
              )}
              <button
                tabIndex={0}
                type="button"
                onClick={() => onOpenDetail(record)}
                className={cn(
                  focusRing,
                  'flex min-w-0 flex-1 flex-wrap items-center gap-x-2 gap-y-1 rounded text-start',
                )}
              >
                <span className={cn(chromeText.sm, 'min-w-0 truncate font-semibold text-ink')}>
                  {title}
                </span>
                <span className="flex flex-wrap items-center gap-1.5">
                  {statusField && statusVal && (
                    <FieldValue field={statusField} record={record} context={context} />
                  )}
                  {inactive && <ArchivedBadge state={inactive} />}
                </span>
              </button>
              {onRowContextMenu && (
                <button
                  tabIndex={0}
                  type="button"
                  aria-label={`Actions for ${title}`}
                  onClick={(event) => {
                    const rect = event.currentTarget.getBoundingClientRect();
                    onRowContextMenu(record, rect.left, rect.bottom + 4);
                  }}
                  className={cn(
                    focusRing,
                    RADIUS_CTRL,
                    'grid size-8 shrink-0 place-items-center text-ink3 hover:bg-panel2 hover:text-ink pointer-coarse:size-11',
                  )}
                >
                  <MoreVerticalIcon aria-hidden="true" className="size-4" />
                </button>
              )}
            </div>

            {metaFields.length > 0 && (
              <dl className="grid grid-cols-2 gap-x-3 gap-y-1 border-t border-edge/60 pt-1.5">
                {metaFields.map((field) => (
                  <div key={field.key} className="min-w-0">
                    <dt className={cn(chromeText.xs, 'truncate text-ink3')}>{field.label}</dt>
                    <dd
                      className={cn(
                        chromeText.xs,
                        'm-0 truncate font-medium text-ink tabular-nums',
                      )}
                    >
                      <FieldValue field={field} record={record} context={context} />
                    </dd>
                  </div>
                ))}
              </dl>
            )}
          </li>
        );
      })}
    </ul>
  );
}
