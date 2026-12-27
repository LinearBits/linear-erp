import { useId, useRef, useState, type DragEvent } from 'react';
import {
  ArrowDownIcon,
  ArrowUpIcon,
  GripVerticalIcon,
  LayoutTemplateIcon,
  RotateCcwIcon,
} from 'lucide-react';
import { announce, Btn, chromeText, cn } from '@linearbits/sdk/ui';
import { Sheet } from '@erp/components/Sheet';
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

const GROUP_HEADING = cn(chromeText.xs, 'font-semibold tracking-wide text-ink3 uppercase');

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
    <Sheet
      open={open}
      onClose={onClose}
      title="Customize the dashboard"
      subtitle={`${formatCount(shown)} of ${countOf(layout.order.length, 'widget')} shown`}
      footer={
        <>
          <Btn
            variant="ghost"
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
      <ErpStack>
        {onTemplates && (
          <div className="flex flex-wrap items-center justify-between gap-2 rounded-[var(--radius)] border border-edge bg-panel2 p-[var(--erp-panel-pad,0.75rem)]">
            <p className={cn(chromeText.sm, 'm-0 min-w-0 flex-1 basis-48 text-ink2')}>
              Not sure where to begin? Pick a dashboard made for your work, then change it here.
            </p>
            <Btn
              icon={<LayoutTemplateIcon aria-hidden="true" className="size-3.5" />}
              onClick={onTemplates}
            >
              See templates
            </Btn>
          </div>
        )}
        <ErpStack
          as="section"
          aria-labelledby={displayId}
          className="rounded-[var(--radius)] border border-edge bg-panel2 p-[var(--erp-panel-pad,0.75rem)]"
        >
          <h3 id={displayId} className={GROUP_HEADING}>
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
        <ErpStack as="section" tight aria-labelledby={widgetsId}>
          <h3 id={widgetsId} className={GROUP_HEADING}>
            Widgets
          </h3>
          <p className={cn(chromeText.sm, 'text-ink3')}>
            Pick the widgets you want, drag them into the order you read them, and set each
            one&rsquo;s width: S is one column, M two, L the full row. Each person arranges their
            own; nobody else&rsquo;s dashboard changes.
          </p>
          <ol className="flex flex-col gap-1.5" aria-label="Dashboard widgets">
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
                    'flex items-start gap-2 rounded-[var(--radius)] border px-2 py-2 transition-colors motion-reduce:transition-none',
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
                        'flex items-center gap-1.5 font-medium text-ink',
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
      </ErpStack>
    </Sheet>
  );
}
