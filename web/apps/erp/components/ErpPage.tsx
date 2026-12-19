import { useId, useState, type ReactNode } from 'react';
import { Pin, PinOff, Rows3, Rows4, type LucideIcon } from 'lucide-react';
import { chromeText, cn, focusRing, RADIUS_CTRL, useModuleScreen } from '@linearbits/sdk/ui';
import { pageTitle, useDocumentTitle } from '@/hooks/useDocumentTitle';
import {
  ERP_DENSITY_LABEL,
  erpPrefsScopeKey,
  nextDensity,
  updateErpPrefs,
  useErpPrefs,
  useErpPrefsSlice,
  withPinToggled,
} from '@erp/hooks/useErpPrefs';
import { useErpSession } from '@erp/hooks/useErpSession';
import {
  createSectionRegistry,
  ErpSection,
  SectionRegistryProvider,
  type ErpSectionProps,
} from '@erp/components/PageKit';
import { ViewOptions } from '@erp/components/ViewOptions';

const HEADER_BUTTON = cn(
  focusRing,
  RADIUS_CTRL,
  'grid size-8 place-items-center text-ink3 transition-colors hover:bg-surface-200 hover:text-ink pointer-coarse:size-11',
);

function PinButton({ title }: { readonly title: string }) {
  const screen = useModuleScreen();
  const session = useErpSession();
  const prefs = useErpPrefs();
  if (!screen) return null;
  const scopeKey = erpPrefsScopeKey(session.status === 'ready' ? session.selection.tenantId : null);
  const pinned = (prefs.pinned[scopeKey] ?? []).some((item) => item.path === screen.path);
  const Icon = pinned ? PinOff : Pin;
  return (
    <button
      type="button"
      aria-pressed={pinned}
      title={pinned ? 'Unpin from the sidebar' : 'Pin to the sidebar'}
      aria-label={`Pin ${title} to the sidebar`}
      onClick={() =>
        updateErpPrefs((prefs) =>
          withPinToggled(prefs, scopeKey, {
            path: screen.path,
            label: title,
            moduleId: screen.moduleId,
          }),
        )
      }
      className={cn(HEADER_BUTTON, pinned && 'text-accent-text')}
    >
      <Icon aria-hidden="true" className="size-5" />
    </button>
  );
}

/**
 * The frame every ERP screen uses: one compact static header (hued module tile,
 * title, subtitle, actions, view options, pin) over a scrolling body.
 * Its colour comes from the module's hue scope; its density, width and lede
 * follow the viewer's view options.
 */
export function ErpPage({
  icon: Icon,
  eyebrow,
  title,
  description,
  actions,
  children,
  bodyClassName,
  fill = false,
}: {
  readonly icon?: LucideIcon | undefined;
  readonly eyebrow?: string | undefined;
  readonly title: string;
  readonly description?: string | undefined;
  readonly actions?: ReactNode;
  readonly children: ReactNode;
  readonly bodyClassName?: string | undefined;
  /** The body fills the remaining height instead of scrolling (canvases). */
  readonly fill?: boolean;
}) {
  const titleId = useId();
  const ledeId = useId();
  const screen = useModuleScreen();
  const contentWidth = useErpPrefsSlice((p) => p.contentWidth);
  const density = useErpPrefsSlice((p) => p.density);
  const showLedes = useErpPrefsSlice((p) => p.showLedes);
  const [registry] = useState(createSectionRegistry);
  useDocumentTitle(pageTitle(eyebrow && eyebrow !== title ? `${title} · ${eyebrow}` : title));
  const TileIcon = Icon ?? screen?.icon;
  return (
    <section
      className="erp-page flex min-h-0 min-w-0 flex-1 flex-col bg-studio"
      aria-labelledby={titleId}
      data-width={fill ? 'full' : contentWidth}
    >
      <header
        className="erp-page__header border-b border-border-default bg-studio @max-[48.01rem]/erp-page:grid-cols-[minmax(0,1fr)_auto]!"
        data-has-actions={Boolean(actions) || undefined}
      >
        <div className="erp-page__identity">
          {TileIcon && (
            <span aria-hidden="true" className="erp-page__icon erp-chip size-9">
              <TileIcon className="size-4" strokeWidth={1.5} />
            </span>
          )}
          <div className="min-w-0">
            {eyebrow && eyebrow !== title && (
              <p className="heading-meta mb-0.5 truncate text-foreground-lighter">{eyebrow}</p>
            )}
            <h1
              id={titleId}
              className="erp-page__title font-medium tracking-tight text-foreground"
            >
              {title}
            </h1>
            {description && showLedes && (
              <p
                id={ledeId}
                className={cn(
                  chromeText.xs,
                  'erp-page__lede mt-0.5 line-clamp-2 max-w-[65ch] text-foreground-light',
                )}
              >
                {description}
              </p>
            )}
          </div>
        </div>
        <div className="erp-page__actions @max-[48.01rem]/erp-page:contents!">
          {actions && (
            <div className="erp-page__action-slot @max-[48.01rem]/erp-page:col-span-full @max-[48.01rem]/erp-page:row-start-2">
              {actions}
            </div>
          )}
          <div className="erp-page__tools inline-flex items-center gap-0.5 @max-[48.01rem]/erp-page:col-start-2 @max-[48.01rem]/erp-page:row-start-1">
            <button
              type="button"
              aria-label={`Cycle density (currently ${ERP_DENSITY_LABEL[density]})`}
              title={`Density: ${ERP_DENSITY_LABEL[density]} (Shift D)`}
              onClick={() => updateErpPrefs((p) => ({ ...p, density: nextDensity(p.density) }))}
              className={cn(HEADER_BUTTON, density === 'compact' && 'text-foreground')}
            >
              {density === 'compact' ? (
                <Rows3 aria-hidden="true" className="size-4" />
              ) : (
                <Rows4 aria-hidden="true" className="size-4" />
              )}
            </button>
            <ViewOptions registry={registry} />
            <PinButton title={title} />
          </div>
        </div>
      </header>
      <div
        className={cn(
          'erp-page__body min-h-0 min-w-0 flex-1',
          fill
            ? 'erp-page__body--fill flex flex-col overflow-hidden'
            : 'overflow-y-auto py-[var(--erp-section-gap,0.75rem)]',
          bodyClassName,
        )}
      >
        <SectionRegistryProvider value={registry}>{children}</SectionRegistryProvider>
      </div>
    </section>
  );
}

/**
 * A titled panel inside a page body. A titled panel folds away like an
 * `ErpSection` (remembered per screen); pass `collapsible={false}` to keep it open.
 */
export function ErpPanel({
  title,
  collapsible = true,
  ...rest
}: Omit<ErpSectionProps, 'title'> & { readonly title?: string | undefined }) {
  return <ErpSection title={title} collapsible={collapsible} {...rest} />;
}
