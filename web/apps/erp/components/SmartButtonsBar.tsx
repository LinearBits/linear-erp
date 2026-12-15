import type { ReactNode } from 'react';
import { Link } from 'react-router-dom';
import { ChevronRight, Ellipsis, type LucideIcon } from 'lucide-react';
import { chromeText, cn, focusRing, RADIUS_CTRL, Skeleton } from '@linearbits/sdk/ui';
import { hueForCategory } from '@linearbits/sdk';
import { erpModulePath } from '@erp/erpPaths';
import { FILTER_PARAM_PREFIX, type RelatedSurface } from '@erp/kit/entityViews';
import { listEntities } from '@erp-platform/api/client';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { ErpMenu } from './ErpMenu';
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
      'group inline-flex min-w-0 items-center gap-2 border border-edge/80 bg-panel px-2.5 py-1.5 text-left transition-colors hover:border-[var(--eh-line)] hover:bg-[var(--eh-soft)]',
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
        <ErpMenu
          label="More related screens"
          align="end"
          icon={<Ellipsis aria-hidden="true" className="size-4" />}
          text={`+${overflow.length}`}
        >
          {(close) => (
            <ul className="flex w-52 flex-col gap-0.5">
              {overflow.map((item) => {
                const Icon = item.icon;
                const rowCls = cn(
                  chromeText.sm,
                  focusRing,
                  'flex w-full items-center gap-2 rounded px-2 py-1.5 text-ink2 hover:bg-panel2 hover:text-ink',
                );
                return (
                  <li key={item.key}>
                    {item.to ? (
                      <Link to={item.to} onClick={close} className={rowCls}>
                        <Icon aria-hidden="true" className="size-3.5 shrink-0 text-ink3" />
                        <span className="min-w-0 flex-1 truncate">{item.label}</span>
                        {item.value !== undefined && (
                          <span className={cn(chromeText.xs, 'font-semibold text-ink tabular-nums')}>
                            {item.value}
                          </span>
                        )}
                        <ChevronRight aria-hidden="true" className="size-3 text-ink3" />
                      </Link>
                    ) : (
                      <button
                        type="button"
                        onClick={() => {
                          close();
                          item.onClick?.();
                        }}
                        className={rowCls}
                      >
                        <Icon aria-hidden="true" className="size-3.5 shrink-0 text-ink3" />
                        <span className="min-w-0 flex-1 truncate">{item.label}</span>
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
          )}
        </ErpMenu>
      )}
    </div>
  );
}

function relatedHref({ module, surface, field }: RelatedSurface, id: string): string {
  const params = new URLSearchParams({ [`${FILTER_PARAM_PREFIX}${field.key}`]: id });
  if (surface.statusTabs?.length) params.set('status', 'all');
  return `${erpModulePath(module.id, surface.id)}?${params.toString()}`;
}

function RelatedSmartTile({
  related,
  id,
}: {
  readonly related: RelatedSurface;
  readonly id: string;
}) {
  const { module, surface, field } = related;
  const count = useErpResource(
    `entity:${surface.entity}:related:${surface.id}:${field.key}:${id}`,
    async (signal) =>
      (
        await listEntities(surface.entity, {
          page: 1,
          size: 1,
          filter: { ...surface.baseFilter, [field.key]: id },
          fields: ['id'],
          signal,
        })
      ).total,
  );
  const Icon = module.icon;
  const total = count.data;
  return (
    <Link
      to={relatedHref(related, id)}
      data-erp-hue={hueForCategory(module.category)}
      style={{ order: total ? 0 : 1 }}
      className={cn(
        focusRing,
        RADIUS_CTRL,
        'group inline-flex min-w-0 items-center gap-2 border border-edge/80 bg-panel px-2.5 py-1.5 text-left transition-colors hover:border-[var(--eh-line)] hover:bg-[var(--eh-soft)]',
        total === 0 && 'opacity-65',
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
          <ErpMenu
            label="More related screens"
            align="end"
            icon={<Ellipsis aria-hidden="true" className="size-4" />}
            text={`+${overflow.length}`}
          >
            {(close) => (
              <ul className="flex w-52 flex-col gap-0.5">
                {overflow.map((item) => {
                  const Icon = item.module.icon;
                  return (
                    <li key={`${item.module.id}/${item.surface.id}/${item.field.key}`}>
                      <Link
                        to={relatedHref(item, id)}
                        onClick={close}
                        className={cn(
                          chromeText.sm,
                          focusRing,
                          'flex items-center gap-2 rounded px-2 py-1.5 text-ink2 hover:bg-panel2 hover:text-ink',
                        )}
                      >
                        <Icon aria-hidden="true" className="size-3.5 shrink-0 text-ink3" />
                        <span className="min-w-0 flex-1 truncate">{item.surface.title}</span>
                        <ChevronRight aria-hidden="true" className="size-3 text-ink3" />
                      </Link>
                    </li>
                  );
                })}
              </ul>
            )}
          </ErpMenu>
        </div>
      )}
    </div>
  );
}
