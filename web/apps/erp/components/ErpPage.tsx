import { createContext, useContext, useId, useRef, useState, type ReactNode } from 'react';
import { Link } from 'react-router-dom';
import {
  BookOpenIcon,
  PinIcon,
  PinOffIcon,
  Rows3Icon,
  Rows4Icon,
  type LucideIcon,
} from 'lucide-react';
import type { ModuleHue } from '@linearbits/sdk';
import {
  cn,
  focusRing,
  PageContainer,
  RADIUS_CTRL,
  useModuleScreen,
  WorkspacePageHeader,
  type PageContainerSize,
} from '@linearbits/sdk/ui';
import { pageTitle, useDocumentTitle } from '@/shell/erpHostSeam';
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
import { moduleDocsHref } from '@erp/kit/moduleDocs';
import { AppCardArt } from '@erp/components/AppCardArt';
import {
  createSectionRegistry,
  ErpSection,
  SectionRegistryProvider,
  type ErpSectionProps,
} from '@erp/components/PageKit';
import { ViewOptions } from '@erp/components/ViewOptions';

const EmbeddedPageContext = createContext(false);

/** Suppresses duplicate headers and page titles when mounting an existing `<ErpPage>` screen inside a tabbed parent page. */
export function ErpEmbeddedPageProvider({ children }: { readonly children: ReactNode }) {
  return <EmbeddedPageContext.Provider value={true}>{children}</EmbeddedPageContext.Provider>;
}

const HEADER_BUTTON = cn(
  focusRing,
  RADIUS_CTRL,
  'grid size-8 place-items-center text-ink2 transition-colors hover:bg-[var(--eh-soft)] hover:text-[var(--eh-ink)] aria-pressed:bg-[var(--eh-soft-2)] aria-pressed:text-[var(--eh-ink)] pointer-coarse:size-11',
);

const DOCS_BUTTON = cn(
  focusRing,
  RADIUS_CTRL,
  'inline-flex h-8 shrink-0 items-center gap-1.5 border border-border-default bg-surface-75 px-2.5 text-[12px] font-medium text-foreground-light transition-colors hover:border-border-control-hover hover:bg-surface-100 hover:text-ink active:scale-[0.98] print:hidden pointer-coarse:h-11 pointer-coarse:px-3',
);

function ModuleDocsButton({
  title,
  hrefOverride,
}: {
  readonly title: string;
  readonly hrefOverride?: string | null | undefined;
}) {
  const screen = useModuleScreen();
  const href =
    hrefOverride !== undefined ? hrefOverride : moduleDocsHref(screen?.moduleId, screen?.path);
  if (!href) return null;
  const label = screen?.moduleTitle
    ? `${screen.moduleTitle} documentation`
    : `${title} documentation`;
  return (
    <Link to={href} aria-label={label} title={label} className={DOCS_BUTTON}>
      <BookOpenIcon aria-hidden="true" className="size-3.5 shrink-0" strokeWidth={1.6} />
      <span className="hidden sm:inline">Docs</span>
    </Link>
  );
}

function PinButton({ title }: { readonly title: string }) {
  const screen = useModuleScreen();
  const session = useErpSession();
  const prefs = useErpPrefs();
  if (!screen) return null;
  const scopeKey = erpPrefsScopeKey(session.status === 'ready' ? session.selection.tenantId : null);
  const pinned = (prefs.pinned[scopeKey] ?? []).some((item) => item.path === screen.path);
  const Icon = pinned ? PinOffIcon : PinIcon;
  return (
    <button
      tabIndex={0}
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
      <Icon aria-hidden="true" className="size-4" />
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
  meta,
  tabs,
  activeTab,
  onTabChange,
  tabsLabel,
  subHeader,
  docsHref,
  actions,
  children,
  bodyClassName,
  fill = false,
  size = 'default',
  hue,
}: {
  readonly icon?: LucideIcon | undefined;
  readonly eyebrow?: string | undefined;
  readonly title: string;
  readonly description?: string | undefined;
  /** Status badges beside the title, or under it on a phone. The actions move to a row of their own before these squeeze the title. */
  readonly meta?: ReactNode;
  /** Optional single-row view switcher rendered in the page header. */
  readonly tabs?: ReactNode;
  readonly activeTab?: string | undefined;
  readonly onTabChange?: ((tab: string) => void) | undefined;
  readonly tabsLabel?: string | undefined;
  /** Optional flush secondary bar rendered directly beneath the header (e.g. full-width tabbed view switchers). */
  readonly subHeader?: ReactNode;
  /** Override the contextual Docs button target (`null` hides it for this page). */
  readonly docsHref?: string | null | undefined;
  readonly actions?: ReactNode;
  readonly children: ReactNode;
  readonly bodyClassName?: string | undefined;
  /** The body fills the remaining height instead of scrolling (canvases). */
  readonly fill?: boolean;
  /** Content width tier (`PageContainer`): `small` forms, `default` details, `large` reports, `full` tables/canvases. */
  readonly size?: PageContainerSize | undefined;
  /** Optional explicit hue override for pages outside a single module route. */
  readonly hue?: ModuleHue | undefined;
}) {
  const embedded = useContext(EmbeddedPageContext);
  const titleId = useId();
  const body = useRef<HTMLDivElement>(null);
  const screen = useModuleScreen();
  const contentWidth = useErpPrefsSlice((p) => p.contentWidth);
  const density = useErpPrefsSlice((p) => p.density);
  const showLedes = useErpPrefsSlice((p) => p.showLedes);
  const [registry] = useState(createSectionRegistry);
  const section = eyebrow && eyebrow !== title ? `${title} · ${eyebrow}` : title;
  useDocumentTitle(embedded ? '' : section === pageTitle(title) ? section : pageTitle(section));
  const TileIcon = Icon ?? screen?.icon;
  const moduleHome = !fill && screen && screen.path === screen.modulePath;
  const effectiveHue = hue ?? screen?.hue;
  const semanticSize: PageContainerSize = fill ? 'full' : size;
  const resolvedSize: PageContainerSize = fill || contentWidth === 'full' ? 'full' : semanticSize;

  if (embedded) {
    return (
      <div
        className={cn(
          'erp-page__embedded flex min-h-0 min-w-0 flex-1 flex-col',
          fill ? 'overflow-hidden' : 'gap-[var(--erp-section-gap,0.75rem)]',
          bodyClassName,
        )}
        data-erp-hue={effectiveHue}
      >
        {(meta || actions) && (
          <div className="flex flex-wrap items-center gap-2 print:hidden">
            {meta ? (
              <div className="flex min-w-0 flex-wrap items-center gap-1.5">{meta}</div>
            ) : null}
            {actions ? (
              <div className="ms-auto flex min-w-0 max-w-full flex-wrap items-center justify-end gap-1.5">
                {actions}
              </div>
            ) : null}
          </div>
        )}
        <div className={cn('min-h-0 min-w-0 flex-1', fill && 'flex flex-col overflow-hidden')}>
          {children}
        </div>
      </div>
    );
  }

  return (
    <section
      className="erp-page flex min-h-0 min-w-0 flex-1 flex-col bg-studio"
      aria-labelledby={titleId}
      data-width={fill ? 'full' : contentWidth}
      data-size={semanticSize}
      data-erp-module-home={moduleHome ? screen.moduleId : undefined}
      data-erp-hue={effectiveHue}
    >
      <WorkspacePageHeader
        id={titleId}
        containerSize={resolvedSize}
        className="erp-page__header px-[var(--erp-page-pad)] sm:px-[var(--erp-page-pad)]"
        innerClassName="gap-x-3 gap-y-1"
        icon={
          moduleHome ? (
            <AppCardArt appId={screen.moduleId} icon={TileIcon} />
          ) : (
            TileIcon && <TileIcon strokeWidth={1.5} />
          )
        }
        accent={effectiveHue ? 'var(--eh-ink)' : undefined}
        eyebrow={eyebrow !== title ? eyebrow : undefined}
        title={title}
        subtitle={showLedes ? description : undefined}
        titleAccessory={meta}
        identityClassName={cn(
          'flex-nowrap gap-x-1.5 sm:gap-x-2.5',
          meta ? 'sm:basis-auto' : undefined,
        )}
        tabs={tabs}
        activeTab={activeTab}
        onTabChange={onTabChange}
        tabsLabel={tabsLabel}
        actions={actions}
        tools={
          <>
            <ModuleDocsButton title={title} hrefOverride={docsHref} />
            <div className="flex shrink-0 items-center gap-0.5 rounded-[var(--erp-tile-radius)] border border-border-default bg-surface-75 p-0.5">
              <button
                tabIndex={0}
                type="button"
                aria-label={`Cycle density (currently ${ERP_DENSITY_LABEL[density]})`}
                title={`Density: ${ERP_DENSITY_LABEL[density]} (Shift D)`}
                onClick={() => updateErpPrefs((p) => ({ ...p, density: nextDensity(p.density) }))}
                className={cn(
                  HEADER_BUTTON,
                  'max-sm:hidden',
                  density === 'compact' && 'text-foreground',
                )}
              >
                {density === 'compact' ? (
                  <Rows3Icon aria-hidden="true" className="size-4" />
                ) : (
                  <Rows4Icon aria-hidden="true" className="size-4" />
                )}
              </button>
              <ViewOptions registry={registry} body={body} />
              <PinButton title={title} />
            </div>
          </>
        }
      />
      {subHeader ? (
        <div
          data-slot="erp-page-subheader"
          className="w-full min-w-0 shrink-0 border-b border-border-default bg-studio px-[var(--erp-page-pad)]"
        >
          <PageContainer size={resolvedSize} className="px-0 sm:px-0">
            {subHeader}
          </PageContainer>
        </div>
      ) : null}
      <div
        ref={body}
        className={cn(
          'erp-page__body min-h-0 min-w-0 flex-1',
          fill
            ? 'erp-page__body--fill flex flex-col overflow-hidden'
            : 'overflow-y-auto py-[var(--erp-section-gap,0.75rem)]',
          bodyClassName,
        )}
      >
        <SectionRegistryProvider value={registry}>
          <PageContainer
            size={resolvedSize}
            className={fill ? 'flex min-h-0 flex-1 flex-col px-0 sm:px-0' : 'px-0 sm:px-0'}
          >
            {children}
          </PageContainer>
        </SectionRegistryProvider>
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
