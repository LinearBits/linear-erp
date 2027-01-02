import { useState, type ReactNode } from 'react';
import { Link } from 'react-router-dom';
import { ChevronRightIcon, type LucideIcon } from 'lucide-react';
import { chromeText, cn, focusRing, RADIUS_CTRL, Skeleton } from '@linearbits/sdk/ui';
import { hueForCategory } from '@linearbits/sdk';
import type { RelatedSurface } from '@erp/kit/entityViews';
import { relatedListPath, useRelatedCount } from './relatedRecordLinks';
import { useRelatedSurfaces } from './ErpRegistry';

export interface SmartButtonItem {
  readonly key: string;
  readonly icon: LucideIcon;
  readonly label: string;
  readonly value?: ReactNode;
  readonly to?: string | undefined;
  readonly onClick?: (() => void) | undefined;
  readonly hue?: string | undefined;
  readonly loading?: boolean | undefined;
  readonly muted?: boolean | undefined;
}

const MAX_INLINE_SMART_BUTTONS = 4;

/**
 * Compact Odoo-style horizontal stat/jump buttons strip for record headers
 * (ported from archived linear-erp `SmartButtonsBar`). Surfaces key related
 * record counts and one-click drill-downs right at the top of a record sheet.
 */
export function SmartButtonsBar({
  items,
  label = 'Related shortcuts',
  className,
}: {
  readonly items: readonly SmartButtonItem[];
  readonly label?: string | undefined;
  readonly className?: string | undefined;
}) {
  if (items.length === 0) return null;
  const inline = items.slice(0, MAX_INLINE_SMART_BUTTONS);
  const overflow = items.slice(MAX_INLINE_SMART_BUTTONS);

  const tileClass = (muted?: boolean) =>
    cn(
      focusRing,
      RADIUS_CTRL,
      'group inline-flex min-w-0 items-center gap-2 border border-edge/80 bg-panel px-2.5 py-1.5 text-start transition-colors hover:border-[var(--eh-line)] hover:bg-[var(--eh-soft)]',
      muted && 'opacity-65',
    );

  return (
    <div
      role="navigation"
      aria-label={label}
      className={cn('mb-2.5 flex flex-wrap items-center gap-1.5', className)}
    >
      {inline.map((item) => {
        const Icon = item.icon;
        const body = (
          <>
            <span className="erp-chip size-6 shrink-0" aria-hidden="true">
              <Icon className="size-3.5" />
            </span>
            <span className="min-w-0">
              <span className={cn(chromeText.xs, 'block font-semibold text-ink tabular-nums')}>
                {item.loading ? <Skeleton className="h-3.5 w-6" /> : (item.value ?? '–')}
              </span>
              <span className={cn(chromeText.xs, 'block max-w-28 truncate text-ink3')}>
                {item.label}
              </span>
            </span>
          </>
        );
        if (item.to) {
          return (
            <Link
              key={item.key}
              to={item.to}
              data-erp-hue={item.hue}
              className={tileClass(item.muted)}
            >
              {body}
            </Link>
          );
        }
        return (
          <button
            tabIndex={0}
            key={item.key}
            type="button"
            data-erp-hue={item.hue}
            onClick={item.onClick}
            className={tileClass(item.muted)}
          >
            {body}
          </button>
        );
      })}

      {overflow.length > 0 && (
        <SmartButtonsOverflowStack
          items={overflow}
          label="More related screens"
        />
      )}
    </div>
  );
}

/**
 * Compact stacked deck of overflow related-module shortcuts: shows overlapping
 * module-hue icon chips + `+N` count and smoothly expands on hover, focus, or click.
 */
function SmartButtonsOverflowStack({
  items,
  label,
}: {
  readonly items: readonly SmartButtonItem[];
  readonly label: string;
}) {
  const [hovered, setHovered] = useState(false);
  const [pinned, setPinned] = useState(false);
  const open = hovered || pinned;
  const preview = items.slice(0, 3);

  return (
    <div
      className="relative inline-flex"
      onMouseEnter={() => setHovered(true)}
      onMouseLeave={() => {
        setHovered(false);
        setPinned(false);
      }}
    >
      <button
        tabIndex={0}
        type="button"
        title={label}
        aria-label={label}
        aria-expanded={open}
        onClick={() => setPinned((prev) => !prev)}
        className={cn(
          focusRing,
          RADIUS_CTRL,
          'group inline-flex min-h-10 items-center gap-1.5 border border-edge/80 bg-panel px-2.5 py-1.5 text-ink2 transition-[border-color,background-color,transform] duration-150 hover:border-border-brand hover:bg-panel2 hover:text-ink active:scale-[0.98]',
        )}
      >
        <span className="inline-flex items-center" aria-hidden="true">
          {preview.map((item, idx) => {
            const Icon = item.icon;
            return (
              <span
                key={item.key}
                data-erp-hue={item.hue}
                className={cn(
                  'erp-chip size-5 ring-2 ring-panel transition-[margin] duration-150 ease-[cubic-bezier(0.23,1,0.32,1)] motion-reduce:transition-none',
                  idx > 0 && '-ms-1.5 group-hover:ms-0.5',
                )}
              >
                <Icon className="size-3" />
              </span>
            );
          })}
        </span>
        <span className={cn(chromeText.xs, 'font-mono font-semibold text-ink tabular-nums')}>
          +{items.length}
        </span>
      </button>

      {open ? (
        <div
          role="region"
          aria-label={label}
          className="absolute end-0 top-full z-40 pt-1.5"
        >
          <ul className="flex w-60 flex-col gap-0.5 rounded-[var(--radius)] border border-edge bg-panel p-1.5 shadow-lg">
            {items.map((item) => {
              const Icon = item.icon;
              const rowCls = cn(
                chromeText.sm,
                focusRing,
                'flex w-full items-center gap-2 rounded px-2 py-1.5 text-ink2 transition-colors hover:bg-[var(--eh-soft)] hover:text-ink',
              );
              const close = () => {
                setHovered(false);
                setPinned(false);
              };
              return (
                <li key={item.key} data-erp-hue={item.hue}>
                  {item.to ? (
                    <Link to={item.to} onClick={close} className={rowCls}>
                      <span className="erp-chip size-5 shrink-0" aria-hidden="true">
                        <Icon className="size-3" />
                      </span>
                      <span className="min-w-0 flex-1 truncate font-medium">{item.label}</span>
                      {item.value !== undefined && (
                        <span className={cn(chromeText.xs, 'font-semibold text-ink tabular-nums')}>
                          {item.value}
                        </span>
                      )}
                      <ChevronRightIcon aria-hidden="true" className="size-3 text-ink3" />
                    </Link>
                  ) : (
                    <button
                      tabIndex={0}
                      type="button"
                      onClick={() => {
                        close();
                        item.onClick?.();
                      }}
                      className={rowCls}
                    >
                      <span className="erp-chip size-5 shrink-0" aria-hidden="true">
                        <Icon className="size-3" />
                      </span>
                      <span className="min-w-0 flex-1 truncate font-medium">{item.label}</span>
                      {item.value !== undefined && (
                        <span className={cn(chromeText.xs, 'font-semibold text-ink tabular-nums')}>
                          {item.value}
                        </span>
                      )}
                    </button>
                  )}
                </li>
              );
            })}
          </ul>
        </div>
      ) : null}
    </div>
  );
}

function RelatedSmartTile({
  related,
  id,
}: {
  readonly related: RelatedSurface;
  readonly id: string;
}) {
  const { module, surface } = related;
  const count = useRelatedCount(related, id);
  const Icon = module.icon;
  const total = count.data;
  return (
    <Link
      to={relatedListPath(related, id)}
      title={count.error ? `${surface.title} count unavailable` : surface.title}
      data-erp-hue={hueForCategory(module.category)}
      style={{ order: total ? 0 : 1 }}
      className={cn(
        focusRing,
        RADIUS_CTRL,
        'group inline-flex min-w-0 items-center gap-2 border border-edge px-2.5 py-1.5 text-start hover:border-[var(--eh-line)] hover:bg-[var(--eh-soft)]',
      )}
    >
      <span className="erp-chip size-6 shrink-0" aria-hidden="true">
        <Icon className="size-3.5" />
      </span>
      <span className="min-w-0">
        <span className={cn(chromeText.xs, 'block font-semibold text-ink tabular-nums')}>
          {count.loading && total === undefined ? (
            <Skeleton className="h-3.5 w-6" />
          ) : total === undefined ? (
            '–'
          ) : (
            total.toLocaleString()
          )}
        </span>
        <span className={cn(chromeText.xs, 'block max-w-28 truncate text-ink3')}>
          {surface.title}
        </span>
      </span>
    </Link>
  );
}

/**
 * Automatic Odoo-style SmartButtons strip for any entity record, discovering
 * related surfaces from `ErpRegistry` and showing live counts at the top of the sheet.
 */
export function EntitySmartButtons({
  entity,
  id,
}: {
  readonly entity: string;
  readonly id: string;
}) {
  const related = useRelatedSurfaces(entity);
  if (related.length === 0) return null;
  const inline = related.slice(0, MAX_INLINE_SMART_BUTTONS);
  const overflow = related.slice(MAX_INLINE_SMART_BUTTONS);

  return (
    <div
      role="navigation"
      aria-label="Related record shortcuts"
      className="mb-2.5 flex flex-wrap items-center gap-1.5"
    >
      {inline.map((item) => (
        <RelatedSmartTile
          key={`${item.module.id}/${item.surface.id}/${item.field.key}`}
          related={item}
          id={id}
        />
      ))}
      {overflow.length > 0 && (
        <div className="order-2">
          <SmartButtonsOverflowStack
            label="More related screens"
            items={overflow.map((item) => ({
              key: `${item.module.id}/${item.surface.id}/${item.field.key}`,
              icon: item.module.icon,
              label: item.surface.title,
              to: relatedListPath(item, id),
              hue: hueForCategory(item.module.category),
            }))}
          />
        </div>
      )}
    </div>
  );
}
