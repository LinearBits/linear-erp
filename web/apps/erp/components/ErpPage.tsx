import { useId, useRef, useState, type ReactNode } from 'react';
import { PinIcon, PinOffIcon, Rows3Icon, Rows4Icon, type LucideIcon } from 'lucide-react';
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
  const titleId = useId();
  const body = useRef<HTMLDivElement>(null);
  const screen = useModuleScreen();
  const contentWidth = useErpPrefsSlice((p) => p.contentWidth);
  const density = useErpPrefsSlice((p) => p.density);
  const showLedes = useErpPrefsSlice((p) => p.showLedes);
  const [registry] = useState(createSectionRegistry);
  useDocumentTitle(pageTitle(eyebrow && eyebrow !== title ? `${title} · ${eyebrow}` : title));
  const TileIcon = Icon ?? screen?.icon;
  const effectiveHue = hue ?? screen?.hue;
  const semanticSize: PageContainerSize = fill ? 'full' : size;
  const resolvedSize: PageContainerSize = fill || contentWidth === 'full' ? 'full' : semanticSize;
  return (
    <section
      className="erp-page flex min-h-0 min-w-0 flex-1 flex-col bg-studio"
      aria-labelledby={titleId}
      data-width={fill ? 'full' : contentWidth}
      data-size={semanticSize}
      data-erp-hue={effectiveHue}
    >
      <WorkspacePageHeader
        id={titleId}
        containerSize={resolvedSize}
        className="erp-page__header px-[var(--erp-page-pad)] sm:px-[var(--erp-page-pad)]"
        icon={TileIcon && <TileIcon strokeWidth={1.5} />}
        accent={effectiveHue ? 'var(--eh-ink)' : undefined}
        eyebrow={eyebrow !== title ? eyebrow : undefined}
        title={title}
        subtitle={showLedes ? description : undefined}
        titleAccessory={meta}
        identityClassName={meta ? 'sm:basis-auto' : undefined}
        actions={actions}
        tools={
          <>
            <button
              tabIndex={0}
              type="button"
              aria-label={`Cycle density (currently ${ERP_DENSITY_LABEL[density]})`}
              title={`Density: ${ERP_DENSITY_LABEL[density]} (Shift D)`}
              onClick={() => updateErpPrefs((p) => ({ ...p, density: nextDensity(p.density) }))}
              className={cn(HEADER_BUTTON, density === 'compact' && 'text-foreground')}
            >
              {density === 'compact' ? (
                <Rows3Icon aria-hidden="true" className="size-4" />
              ) : (
                <Rows4Icon aria-hidden="true" className="size-4" />
              )}
            </button>
            <ViewOptions registry={registry} body={body} />
            <PinButton title={title} />
          </>
        }
      />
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
