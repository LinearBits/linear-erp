import { EyeOffIcon } from 'lucide-react';
import { cn } from '@linearbits/sdk/ui';
import { widgetMeta, type DashboardWidgetId, type WidgetSpan } from '../lib/dashboardLayout';
import type { DashboardTemplateWidget } from '../lib/dashboardTemplates';
import { WIDGET_ICONS } from './widgetIcons';

const PICTURE_SPAN: Readonly<Record<WidgetSpan, string>> = {
  full: 'col-span-3',
  wide: 'col-span-2',
  narrow: 'col-span-1',
};

/**
 * A small drawing of a dashboard at its real widths. It is decoration: the
 * names are always listed as text beside it. The small one shows icons only.
 */
export function DashboardLayoutPicture({
  widgets,
  isBlocked,
  large = false,
}: {
  readonly widgets: readonly DashboardTemplateWidget[];
  /** Widgets that stay empty for this viewer are drawn as an outline. */
  readonly isBlocked: (id: DashboardWidgetId) => boolean;
  readonly large?: boolean | undefined;
}) {
  return (
    <span
      aria-hidden="true"
      data-layout-picture
      className={cn(
        'grid grid-cols-3 rounded-[var(--radius)] border border-edge bg-panel2',
        large ? 'gap-1.5 p-2' : 'gap-1 p-1.5',
      )}
    >
      {widgets.map(({ id, span }) => {
        const blocked = isBlocked(id);
        const Icon = blocked ? EyeOffIcon : WIDGET_ICONS[id];
        return (
          <span
            key={id}
            data-span={span}
            className={cn(
              'flex min-w-0 items-center justify-center gap-1.5 rounded-[calc(var(--radius)-2px)] border',
              PICTURE_SPAN[span],
              large ? 'h-14 px-2' : id === 'kpis' ? 'h-4' : 'h-7',
              blocked
                ? 'border-dashed border-edge text-ink3'
                : 'border-[var(--eh-line)] bg-[var(--eh-soft)] text-[var(--eh-ink)]',
            )}
          >
            <Icon className={large ? 'size-4 shrink-0' : 'size-3 shrink-0'} strokeWidth={1.75} />
            {large && (
              <span className="hidden truncate text-[12px] text-ink sm:inline">
                {widgetMeta(id).title}
              </span>
            )}
          </span>
        );
      })}
    </span>
  );
}
