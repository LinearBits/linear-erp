import { useState, type ReactNode, type RefObject } from 'react';
import {
  ArrowUpRightIcon,
  ChevronsDownUpIcon,
  ChevronsUpDownIcon,
  RotateCcwIcon,
  ShieldIcon,
  SlidersHorizontalIcon,
} from 'lucide-react';
import { chromeText, cn, focusRing, RADIUS_CTRL, useModuleScreen } from '@linearbits/sdk/ui';
import { erpPathInCompany } from '@erp/erpPaths';
import { useErpSession } from '@erp/hooks/useErpSession';
import { CopyButton } from './CopyButton';
import { ErpMenu } from '@erp/components/ErpMenu';
import { openErpRoleAccess } from '@erp/hooks/erpEvents';
import {
  ErpSwitch,
  sectionFoldValue,
  sectionPrefKey,
  type SectionRegistry,
  useRegisteredSections,
} from '@erp/components/PageKit';
import { Segments } from '@erp/components/Segments';
import {
  ERP_DENSITIES,
  ERP_DENSITY_LABEL,
  updateErpPrefs,
  useErpPrefs,
  withScreenPrefsPatch,
  withScreenPrefsReset,
  type ErpContentWidth,
  type ErpDensity,
} from '@erp/hooks/useErpPrefs';
import { useScreenKey } from '@erp/hooks/useScreenPref';

const DENSITY_OPTIONS = ERP_DENSITIES.map((value) => ({ value, label: ERP_DENSITY_LABEL[value] }));

const WIDTH_OPTIONS = [
  { value: 'full', label: 'Full width' },
  { value: 'contained', label: 'Centered' },
] as const satisfies readonly { value: ErpContentWidth; label: string }[];

function Group({ title, children }: { readonly title: string; readonly children: ReactNode }) {
  return (
    <div className="flex flex-col gap-1.5 px-1.5 py-1.5">
      <p className="heading-meta m-0 text-foreground-lighter">{title}</p>
      {children}
    </div>
  );
}

const ROW_BUTTON = cn(
  focusRing,
  RADIUS_CTRL,
  chromeText.xs,
  'inline-flex items-center gap-1.5 px-2 py-1 font-medium text-ink2 transition-colors hover:bg-surface-200 hover:text-ink disabled:opacity-50',
);

function ScreenActions({
  body,
  close,
}: {
  readonly body: RefObject<HTMLDivElement | null>;
  readonly close: () => void;
}) {
  const screen = useModuleScreen();
  const session = useErpSession();
  const [headings] = useState(() =>
    Array.from(body.current?.querySelectorAll<HTMLElement>('h2,h3') ?? []).filter(
      (heading) =>
        heading.textContent?.trim() && !heading.closest('[hidden],[inert],[aria-hidden="true"]'),
    ),
  );
  const path = screen?.path;
  const selection = session.status === 'ready' ? session.selection : undefined;
  const href =
    path && selection?.companyId
      ? erpPathInCompany(path, selection.tenantId, selection.companyId)
      : path;
  if (!href && !headings.length) return null;
  return (
    <Group title="Navigate">
      {href && (
        <div className="flex flex-wrap items-center gap-1">
          <CopyButton
            value={new URL(href, window.location.origin).href}
            label="Copy screen link"
            text="Copy screen link"
            className={ROW_BUTTON}
          />
          <a
            className={ROW_BUTTON}
            href={href}
            target="_blank"
            rel="noopener noreferrer"
            onClick={close}
          >
            <ArrowUpRightIcon aria-hidden="true" className="size-3.5" />
            Open in new tab
          </a>
        </div>
      )}
      {headings.length > 0 && (
        <div
          className="flex max-h-40 flex-col overflow-y-auto"
          role="group"
          aria-label="Jump to section"
        >
          {headings.map((heading, index) => (
            <button
              key={index}
              tabIndex={0}
              type="button"
              className={cn(ROW_BUTTON, 'text-start', heading.tagName === 'H3' && 'ps-5')}
              onClick={() => {
                close();
                const target = heading.querySelector('button') ?? heading;
                if (target === heading) heading.tabIndex = -1;
                target.focus({ preventScroll: true });
                heading.scrollIntoView?.({ block: 'start' });
              }}
            >
              {heading.textContent}
            </button>
          ))}
        </div>
      )}
    </Group>
  );
}

/**
 * The page header's view options: density, width, which chrome shows, and the
 * screen's folding sections. Every toggle applies at once and is remembered.
 */
export function ViewOptions({
  registry,
  body,
}: {
  readonly registry: SectionRegistry | null;
  readonly body?: RefObject<HTMLDivElement | null>;
}) {
  const prefs = useErpPrefs();
  const screenKey = useScreenKey();
  const sections = useRegisteredSections(registry);
  const hasScreenChoices = Boolean(prefs.screenPrefs[screenKey]);
  const foldAll = (folded: boolean) => {
    for (const section of sections) section.setFolded?.(folded);
    const remembered = sections.filter((section) => !section.setFolded);
    if (!remembered.length) return;
    updateErpPrefs((p) =>
      withScreenPrefsPatch(
        p,
        screenKey,
        Object.fromEntries(
          remembered.map((section) => [
            sectionPrefKey(section.id),
            sectionFoldValue(section, folded),
          ]),
        ),
      ),
    );
  };

  return (
    <ErpMenu
      label="View options"
      icon={<SlidersHorizontalIcon aria-hidden="true" className="size-5" />}
    >
      {(close) => (
        <div className="flex w-80 max-w-[calc(100vw-2rem)] flex-col divide-y divide-border-muted">
          {body && <ScreenActions body={body} close={close} />}
          <Group title="Density">
            <Segments<ErpDensity>
              label="Density"
              options={DENSITY_OPTIONS}
              value={prefs.density}
              onChange={(density) => updateErpPrefs((p) => ({ ...p, density }))}
            />
          </Group>
          <Group title="Page width">
            <Segments<ErpContentWidth>
              label="Page width"
              options={WIDTH_OPTIONS}
              value={prefs.contentWidth}
              onChange={(contentWidth) => updateErpPrefs((p) => ({ ...p, contentWidth }))}
            />
          </Group>
          <Group title="Show">
            <ErpSwitch
              label="Page descriptions"
              checked={prefs.showLedes}
              onChange={(showLedes) => updateErpPrefs((p) => ({ ...p, showLedes }))}
            />
            <ErpSwitch
              label="Summary tiles"
              hint="Shift K"
              checked={prefs.showKpis}
              onChange={(showKpis) => updateErpPrefs((p) => ({ ...p, showKpis }))}
            />
            <ErpSwitch
              label="Focus mode"
              hint="Hides the sidebar · Shift F"
              checked={prefs.focusMode}
              onChange={(focusMode) => updateErpPrefs((p) => ({ ...p, focusMode }))}
            />
          </Group>
          <Group title="This screen">
            <div className="flex flex-wrap gap-1">
              <button
                tabIndex={0}
                type="button"
                className={ROW_BUTTON}
                disabled={sections.length === 0}
                onClick={() => foldAll(false)}
              >
                <ChevronsUpDownIcon aria-hidden="true" className="size-3.5" />
                Expand all
              </button>
              <button
                tabIndex={0}
                type="button"
                className={ROW_BUTTON}
                disabled={sections.length === 0}
                onClick={() => foldAll(true)}
              >
                <ChevronsDownUpIcon aria-hidden="true" className="size-3.5" />
                Collapse all
              </button>
              <button
                tabIndex={!hasScreenChoices ? -1 : 0}
                type="button"
                className={ROW_BUTTON}
                disabled={!hasScreenChoices}
                onClick={() => updateErpPrefs((p) => withScreenPrefsReset(p, screenKey))}
              >
                <RotateCcwIcon aria-hidden="true" className="size-3.5" />
                Reset layout
              </button>
              <button
                tabIndex={0}
                type="button"
                className={ROW_BUTTON}
                onClick={() => {
                  close();
                  openErpRoleAccess();
                }}
              >
                <ShieldIcon aria-hidden="true" className="size-3.5" />
                My roles & access
              </button>
            </div>
            <p className={cn(chromeText.xs, 'm-0 text-ink3')}>
              <kbd className="erp-kbd">Shift D</kbd> density ·{' '}
              <kbd className="erp-kbd">Shift W</kbd> width · <kbd className="erp-kbd">g</kbd> go to
            </p>
          </Group>
        </div>
      )}
    </ErpMenu>
  );
}
