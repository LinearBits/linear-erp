import { useId, useRef, useState, type ReactNode, type UIEvent } from 'react';
import { Link } from 'react-router-dom';
import { ChevronRight, Info, Pin, PinOff, Rows3, Rows4, type LucideIcon } from 'lucide-react';
import { chromeText, cn, focusRing, RADIUS_CTRL, useModuleScreen } from '@linearbits/sdk/ui';
import { pageTitle, useDocumentTitle } from '@/hooks/useDocumentTitle';
import { ERP_PATHS } from '@erp/erpPaths';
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
      className={cn(HEADER_BUTTON, pinned && 'text-[var(--eh-ink)]')}
    >
      <Icon aria-hidden="true" className="size-5" />
    </button>
  );
}

function Crumbs({
  eyebrow,
  title,
}: {
  readonly eyebrow?: string | undefined;
  readonly title: string;
}) {
  const screen = useModuleScreen();
  const crumbClass = cn(focusRing, 'rounded-sm hover:underline underline-offset-2');
  if (!screen) {
    return eyebrow ? (
      <p className={cn(chromeText.xs, 'erp-page__eyebrow truncate text-ink3')}>{eyebrow}</p>
    ) : null;
  }
  const atModuleRoot = screen.path === screen.modulePath;
  const crumbs: { label: string; to?: string }[] = [{ label: 'ERP', to: ERP_PATHS.workspace }];
  if (screen.category !== screen.moduleTitle) crumbs.push({ label: screen.category });
  if (!atModuleRoot && screen.moduleTitle !== title)
    crumbs.push({ label: screen.moduleTitle, to: screen.modulePath });
  return (
    <nav aria-label="Breadcrumb" className="erp-crumbs min-w-0">
      <ol className={cn(chromeText.xs, 'flex min-w-0 items-center gap-1 text-ink3')}>
        {crumbs.map((crumb, index) => (
          <li key={crumb.label} className="flex min-w-0 items-center gap-1">
            {index > 0 && (
              <ChevronRight aria-hidden="true" className="size-3 shrink-0 rtl:-scale-x-100" />
            )}
            {crumb.to ? (
              <Link to={crumb.to} className={cn(crumbClass, 'truncate')}>
                {crumb.label}
              </Link>
            ) : (
              <span className="truncate">{crumb.label}</span>
            )}
          </li>
        ))}
      </ol>
    </nav>
  );
}

/**
 * The frame every ERP screen uses: one compact header (hued module tile,
 * breadcrumb, title, lede, actions, view options, pin) over a scrolling body.
 * Its colour comes from the module's hue scope; its density, width, lede and
 * header behaviour follow the viewer's view options.
 */
function scrollsVertically(el: HTMLElement): boolean {
  if (el.scrollHeight <= el.clientHeight + 1) return false;
  const { overflowY } = getComputedStyle(el);
  return overflowY === 'auto' || overflowY === 'scroll';
}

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
  const condenseHeader = useErpPrefsSlice((p) => p.condenseHeader);
  const showLedes = useErpPrefsSlice((p) => p.showLedes);
  const [registry] = useState(createSectionRegistry);
  const headerRef = useRef<HTMLElement>(null);
  useDocumentTitle(pageTitle(eyebrow && eyebrow !== title ? `${title} · ${eyebrow}` : title));
  const TileIcon = Icon ?? screen?.icon;
  const trackScroll = (body: HTMLElement) => {
    const header = headerRef.current;
    if (!header) return;
    const scrolled = body.scrollTop > 8;
    if ((header.dataset['scrolled'] === 'true') !== scrolled) {
      header.dataset['scrolled'] = String(scrolled);
    }
    // Hysteresis: slimming the header grows the body, so a page that barely
    // overflows would otherwise flip between the two states on every scroll.
    const condensed = header.dataset['condensed'] === 'true';
    const next = condensed
      ? body.scrollTop > 4
      : body.scrollTop > 48 && body.scrollHeight - body.clientHeight > 120;
    if (next !== condensed) header.dataset['condensed'] = String(next);
  };
  const onBodyScroll = (event: UIEvent<HTMLDivElement>) => trackScroll(event.currentTarget);
  // A fill page scrolls inside its own pane; the header follows the pane that
  // scrolls vertically (a table's sideways scroll leaves it alone).
  const onPaneScroll = (event: UIEvent<HTMLDivElement>) => {
    const pane = event.target;
    const frame = event.currentTarget;
    // Portalled sheets bubble here through React; nested scrollers are not the pane.
    if (!(pane instanceof HTMLElement) || !frame.contains(pane) || !scrollsVertically(pane)) return;
    for (let el = pane.parentElement; el && el !== frame; el = el.parentElement) {
      if (scrollsVertically(el)) return;
    }
    trackScroll(pane);
  };
  return (
    <section
      className="erp-page flex min-h-0 min-w-0 flex-1 flex-col bg-studio"
      aria-labelledby={titleId}
      data-width={fill ? 'full' : contentWidth}
      data-condense={condenseHeader || undefined}
    >
      <header
        ref={headerRef}
        className="erp-page__header border-b border-border-default bg-surface-100 @max-[48.01rem]/erp-page:grid-cols-[minmax(0,1fr)_auto]!"
        data-has-actions={Boolean(actions) || undefined}
      >
        <div className="erp-page__identity">
          {TileIcon && (
            <span aria-hidden="true" className="erp-page__icon erp-chip size-9">
              <TileIcon className="size-4" />
            </span>
          )}
          <div className="min-w-0">
            <Crumbs eyebrow={eyebrow} title={title} />
            <div className="flex items-center gap-1.5">
              <h1 id={titleId} className="heading-section erp-page__title font-semibold tracking-tight text-ink">
                {title}
              </h1>
              {description && (
                <button
                  type="button"
                  aria-pressed={showLedes}
                  aria-controls={showLedes ? ledeId : undefined}
                  aria-label={showLedes ? 'Hide page description' : 'Show page description'}
                  title={showLedes ? 'Hide page description' : description}
                  onClick={() => updateErpPrefs((p) => ({ ...p, showLedes: !p.showLedes }))}
                  className={cn(
                    focusRing,
                    'grid size-5 shrink-0 place-items-center rounded-md text-ink3 transition-colors hover:bg-surface-200 hover:text-ink pointer-coarse:size-11',
                    showLedes && 'text-[var(--eh-ink)]',
                  )}
                >
                  <Info aria-hidden="true" className="size-3.5" />
                </button>
              )}
            </div>
            {description && showLedes && (
              <p
                id={ledeId}
                className={cn(
                  chromeText.xs,
                  'erp-page__lede mt-0.5 line-clamp-2 max-w-[65ch] text-ink3',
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
          <div className="erp-page__tools inline-flex items-center gap-0.5 rounded-[var(--radius)] border border-border-default bg-surface-75 p-0.5 @max-[48.01rem]/erp-page:col-start-2 @max-[48.01rem]/erp-page:row-start-1">
            <button
              type="button"
              aria-label={`Cycle density (currently ${ERP_DENSITY_LABEL[density]})`}
              title={`Density: ${ERP_DENSITY_LABEL[density]} (Shift D)`}
              onClick={() => updateErpPrefs((p) => ({ ...p, density: nextDensity(p.density) }))}
              className={cn(HEADER_BUTTON, density === 'compact' && 'text-[var(--eh-ink)]')}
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
        onScroll={fill ? undefined : onBodyScroll}
        onScrollCapture={fill ? onPaneScroll : undefined}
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
