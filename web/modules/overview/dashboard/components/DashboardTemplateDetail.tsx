import { useId, type ReactNode } from 'react';
import { Link } from 'react-router-dom';
import { chromeText, cn, focusRing } from '@linearbits/sdk/ui';
import { countOf } from '@erp/kit/format';
import { spanName, widgetMeta, type DashboardWidgetId } from '../lib/dashboardLayout';
import { knownWidgets, periodName, type DashboardTemplate } from '../lib/dashboardTemplates';
import { widgetBuilderPath } from '../lib/dashboardDesigner';
import { widgetPreset } from '../lib/widgetPresets';
import { DashboardLayoutPicture } from './DashboardLayoutPicture';
import { WIDGET_ICONS } from './widgetIcons';

const HEADING = cn(chromeText.sm, 'm-0 font-semibold text-ink');

function Fact({ name, children }: { readonly name: string; readonly children: ReactNode }) {
  return (
    <div className="flex items-baseline gap-1.5">
      <dt className="text-ink3">{name}</dt>
      <dd className="m-0 font-medium text-ink">{children}</dd>
    </div>
  );
}

/** What a dashboard template shows, in a picture and in words, before anybody uses it. */
export function DashboardTemplateDetail({
  template,
  blockOf,
  canConfigure,
  onLeave,
}: {
  readonly template: DashboardTemplate;
  /** Why a widget stays empty for this viewer; null when they can see it. */
  readonly blockOf: (id: DashboardWidgetId) => string | null;
  readonly canConfigure: boolean;
  /** The person follows a link to the widget builder. */
  readonly onLeave: () => void;
}) {
  const showsId = useId();
  const companyId = useId();
  const { payload, description } = template;
  const widgets = knownWidgets(payload);
  const blocked = widgets.filter((widget) => blockOf(widget.id) !== null).length;
  const companyWidgets = (payload.companyWidgets ?? []).flatMap((id) => widgetPreset(id) ?? []);
  const period = periodName(payload.period);
  return (
    <div className="flex min-w-0 flex-col gap-3">
      {description && <p className={cn(chromeText.sm, 'm-0 text-ink2')}>{description}</p>}
      <DashboardLayoutPicture large widgets={widgets} isBlocked={(id) => blockOf(id) !== null} />
      <dl
        className={cn(
          chromeText.xs,
          'm-0 flex flex-wrap gap-x-4 gap-y-1 rounded-[var(--radius)] bg-panel2 px-3 py-2',
        )}
      >
        {period && <Fact name="Period">{period}</Fact>}
        {payload.charts !== undefined && (
          <Fact name="Trend charts">{payload.charts ? 'On' : 'Off'}</Fact>
        )}
        {payload.comparisons !== undefined && (
          <Fact name="Compare periods">{payload.comparisons ? 'On' : 'Off'}</Fact>
        )}
      </dl>
      <section aria-labelledby={showsId} className="flex flex-col gap-2">
        <h3 id={showsId} className={HEADING}>
          {countOf(widgets.length, 'widget')}
        </h3>
        {blocked > 0 && (
          <p role="note" className={cn(chromeText.xs, 'm-0 text-warn')}>
            {`${countOf(blocked, 'widget')} of ${widgets.length} unavailable`}
          </p>
        )}
        <ol className="m-0 grid list-none grid-cols-1 gap-2 p-0 sm:grid-cols-2">
          {widgets.map(({ id, span }) => {
            const meta = widgetMeta(id);
            const Icon = WIDGET_ICONS[id];
            const block = blockOf(id);
            return (
              <li
                key={id}
                className="flex min-w-0 items-start gap-2 rounded-[var(--radius)] border border-edge px-2.5 py-2"
              >
                <span aria-hidden="true" className="erp-chip mt-0.5 size-6 shrink-0">
                  <Icon className="size-3.5" />
                </span>
                <span className="min-w-0 flex-1">
                  <span
                    className={cn(
                      chromeText.sm,
                      'flex flex-wrap items-baseline justify-between gap-1 font-medium text-ink',
                    )}
                  >
                    {meta.title}
                    <span className={cn(chromeText.xs, 'font-normal text-[var(--eh-ink)]')}>
                      {spanName(span)}
                    </span>
                  </span>
                  <span className={cn(chromeText.xs, 'block text-ink3')}>{meta.description}</span>
                  {block && (
                    <span className={cn(chromeText.xs, 'block text-warn')}>
                      {`Not shown to you. ${block}`}
                    </span>
                  )}
                </span>
              </li>
            );
          })}
        </ol>
      </section>
      {canConfigure && companyWidgets.length > 0 && (
        <section
          aria-labelledby={companyId}
          className="flex flex-col gap-2 rounded-[var(--radius)] border border-edge bg-panel2/40 p-3"
        >
          <h3 id={companyId} className={HEADING}>
            Goes well with
          </h3>
          <p className={cn(chromeText.xs, 'm-0 text-ink3')}>
            Widgets you publish here appear for everyone in the company.
          </p>
          <ul className="m-0 flex list-none flex-col gap-2 p-0">
            {companyWidgets.map((item) => (
              <li key={item.id} className="min-w-0">
                <Link
                  to={widgetBuilderPath('main', { preset: item.id })}
                  onClick={onLeave}
                  className={cn(
                    chromeText.sm,
                    focusRing,
                    'rounded-[calc(var(--radius)-2px)] font-medium text-[var(--eh-ink)] hover:underline',
                  )}
                >
                  {`Set up ${item.title}`}
                </Link>
                <span className={cn(chromeText.xs, 'block text-ink3')}>{item.description}</span>
              </li>
            ))}
          </ul>
        </section>
      )}
    </div>
  );
}
