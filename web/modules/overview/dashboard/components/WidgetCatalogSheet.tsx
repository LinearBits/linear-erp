import { useId, useRef, useState, type DragEvent } from 'react';
import {
  ArrowDownIcon,
  ArrowUpIcon,
  GripVerticalIcon,
  LayoutGridIcon,
  LayoutTemplateIcon,
  RotateCcwIcon,
} from 'lucide-react';
import { announce, Btn, chromeText, cn } from '@linearbits/sdk/ui';
import { ErpDialog } from '@erp/components/ErpDialog';
import { ErpStack, ErpSwitch } from '@erp/components/PageKit';
import { countOf, formatCount } from '@erp/kit/format';
import {
  canResize,
  isDefaultLayout,
  moveWidget,
  placeWidget,
  resizeWidget,
  toggleWidget,
  visibleWidgets,
  widgetMeta,
  widgetSpan,
  DEFAULT_DASHBOARD_LAYOUT,
  type DashboardLayout,
  type DashboardWidgetId,
} from '../lib/dashboardLayout';
import type { DashboardDisplay } from '../hooks/useDashboardDisplay';
import { announceMove, IconButton, SpanPicker } from './ArrangeControls';
import { WIDGET_ICONS } from './widgetIcons';

const DRAG_TYPE = 'application/x-erp-dashboard-widget';

/**
 * The widget catalog (linear-erp WidgetCatalog / DashboardDesigner): how the
 * widgets draw, then every widget the dashboard offers, shown or hidden, in
 * the viewer's order (drag a row, or use its arrows) and at the width they pick.
 */
export function WidgetCatalogSheet({
  open,
  onClose,
  layout,
  onChange,
  display,
  onTemplates,
}: {
  readonly open: boolean;
  readonly onClose: () => void;
  readonly layout: DashboardLayout;
  readonly onChange: (change: (layout: DashboardLayout) => DashboardLayout) => void;
  readonly display: DashboardDisplay;
  /** Opens the ready dashboards instead of this sheet. */
  readonly onTemplates?: (() => void) | undefined;
}) {
  const displayId = useId();
  const widgetsId = useId();
  const shown = visibleWidgets(layout).length;
  const isDefault = isDefaultLayout(layout) && display.charts && display.comparisons;
  const [dragging, setDragging] = useState<DashboardWidgetId | null>(null);
  const [over, setOver] = useState<DashboardWidgetId | null>(null);
  const doneRef = useRef<HTMLButtonElement>(null);

  const drop = (event: DragEvent<HTMLElement>, target: DashboardWidgetId) => {
    event.preventDefault();
    const id = (event.dataTransfer.getData(DRAG_TYPE) as DashboardWidgetId) || dragging;
    setDragging(null);
    setOver(null);
    if (id && id !== target)
      onChange((current) => placeWidget(current, id, current.order.indexOf(target)));
  };

  const move = (id: DashboardWidgetId, index: number, delta: -1 | 1) => {
    onChange((current) => moveWidget(current, id, delta));
    announceMove(widgetMeta(id).title, index + delta + 1, layout.order.length);
  };

  return (
    <ErpDialog
      open={open}
      onClose={onClose}
      size="xlarge"
      padded={false}
      leading={
        <span className="grid size-8 place-items-center rounded-[var(--radius)] border border-border-default bg-surface-100 text-ink2">
          <LayoutGridIcon className="size-4" aria-hidden="true" />
        </span>
      }
      title="Customize the dashboard"
      subtitle={`${formatCount(shown)} of ${countOf(layout.order.length, 'widget')} shown`}
      className="md:max-w-[min(70rem,calc(100vw-2rem))]"
      footer={
        <>
          <Btn
            variant="ghost"
            className="me-auto"
            icon={<RotateCcwIcon className="size-3.5" />}
            disabled={isDefault}
            onClick={() => {
              onChange(() => DEFAULT_DASHBOARD_LAYOUT);
              display.setCharts(true);
              display.setComparisons(true);
              announce('The dashboard is back to its default widgets.');
              doneRef.current?.focus();
            }}
          >
            Reset to default
          </Btn>
          <Btn ref={doneRef} variant="primary" onClick={onClose}>
            Done
          </Btn>
        </>
      }
    >
      <div className="grid min-h-0 flex-1 grid-cols-1 divide-y divide-border-default lg:grid-cols-[minmax(0,20rem)_minmax(0,1fr)] lg:divide-x lg:divide-y-0 lg:overflow-hidden">
        <div className="flex min-w-0 flex-col gap-4 bg-surface-75/40 p-4 sm:p-5 lg:overflow-y-auto">
          {onTemplates && (
            <div className="flex flex-col gap-2.5 rounded-[var(--radius)] border border-edge bg-panel p-3.5">
              <p className={cn(chromeText.sm, 'm-0 text-ink2')}>
                Not sure where to begin? Pick a dashboard made for your work, then change it here.
              </p>
              <Btn
                icon={<LayoutTemplateIcon aria-hidden="true" className="size-3.5" />}
                onClick={onTemplates}
                className="self-start"
              >
                See templates
              </Btn>
            </div>
          )}
          <ErpStack
            as="section"
            aria-labelledby={displayId}
            className="rounded-[var(--radius)] border border-edge bg-panel p-3.5"
          >
            <h3 id={displayId} className={cn(chromeText.sm, 'm-0 font-semibold text-ink')}>
              Display
            </h3>
            <ErpSwitch
              label="Trend charts"
              hint="Daily charts on the revenue and sales widgets, sparklines on the figures."
              checked={display.charts}
              onChange={display.setCharts}
            />
            <ErpSwitch
              label="Compare with the previous period"
              hint="The change since the period before, on the figures and the revenue widget."
              checked={display.comparisons}
              onChange={display.setComparisons}
            />
          </ErpStack>
          <p className={cn(chromeText.xs, 'm-0 text-ink3')}>
            Drag widgets into reading order and set each width: S is one column, M two, L the full
            row. Each person arranges their own dashboard.
          </p>
        </div>
        <ErpStack as="section" tight aria-labelledby={widgetsId} className="min-w-0 p-4 sm:p-5 lg:overflow-y-auto">
          <h3 id={widgetsId} className={cn(chromeText.sm, 'm-0 font-semibold text-ink')}>
            Widgets
          </h3>
          <ol className="grid grid-cols-1 gap-2 xl:grid-cols-2" aria-label="Dashboard widgets">
            {layout.order.map((id, index) => {
              const meta = widgetMeta(id);
              const Icon = WIDGET_ICONS[id];
              const visible = !layout.hidden.includes(id);
              const inputId = `dashboard-widget-${id}`;
              return (
                <li
                  key={id}
                  draggable
                  onDragStart={(event) => {
                    event.dataTransfer.setData(DRAG_TYPE, id);
                    event.dataTransfer.effectAllowed = 'move';
                    setDragging(id);
                  }}
                  onDragEnd={() => {
                    setDragging(null);
                    setOver(null);
                  }}
                  onDragOver={(event) => {
                    if (!dragging || dragging === id) return;
                    event.preventDefault();
                    event.dataTransfer.dropEffect = 'move';
                    setOver(id);
                  }}
                  onDragLeave={() => setOver((current) => (current === id ? null : current))}
                  onDrop={(event) => drop(event, id)}
                  className={cn(
                    'flex items-start gap-2 rounded-[var(--radius)] border px-2.5 py-2 transition-colors motion-reduce:transition-none',
                    visible
                      ? 'border-[var(--eh-line)] bg-[var(--eh-soft)]'
                      : 'border-edge bg-panel2 opacity-75',
                    dragging === id && 'opacity-40',
                    over === id && 'ring-2 ring-[var(--eh)] ring-inset',
                  )}
                >
                  <GripVerticalIcon
                    aria-hidden="true"
                    className="mt-1 size-3.5 shrink-0 cursor-grab text-ink3 active:cursor-grabbing"
                  />
                  <input
                    id={inputId}
                    type="checkbox"
                    checked={visible}
                    onChange={() => onChange((current) => toggleWidget(current, id))}
                    className="mt-1 size-4 shrink-0 accent-[var(--eh)]"
                  />
                  <span aria-hidden="true" className="erp-chip mt-0.5 size-6">
                    <Icon className="size-3.5" />
                  </span>
                  <label htmlFor={inputId} className="min-w-0 flex-1 cursor-pointer">
                    <span
                      className={cn(
                        chromeText.sm,
                        'flex flex-wrap items-center gap-1.5 font-medium text-ink',
                      )}
                    >
                      {meta.title}
                      <span className={cn(chromeText.tight, 'font-normal text-ink3')}>
                        {meta.group}
                      </span>
                    </span>
                    <span className={cn(chromeText.xs, 'block text-ink3')}>{meta.description}</span>
                  </label>
                  <span className="flex shrink-0 flex-col items-end gap-1">
                    <span className="flex items-center">
                      <IconButton
                        label={`Move ${meta.title} up`}
                        icon={ArrowUpIcon}
                        control="move"
                        disabled={index === 0}
                        onClick={() => move(id, index, -1)}
                      />
                      <IconButton
                        label={`Move ${meta.title} down`}
                        icon={ArrowDownIcon}
                        control="move"
                        disabled={index === layout.order.length - 1}
                        onClick={() => move(id, index, 1)}
                      />
                    </span>
                    {canResize(id) && (
                      <SpanPicker
                        title={meta.title}
                        value={widgetSpan(layout, id)}
                        onChange={(span) => onChange((current) => resizeWidget(current, id, span))}
                      />
                    )}
                  </span>
                </li>
              );
            })}
          </ol>
        </ErpStack>
      </div>
    </ErpDialog>
  );
}
