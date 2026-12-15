import type { ReactNode } from 'react';
import {
  ChevronsDownUp,
  ChevronsUpDown,
  RotateCcw,
  Shield,
  SlidersHorizontal,
} from 'lucide-react';
import { chromeText, cn, focusRing, RADIUS_CTRL } from '@linearbits/sdk/ui';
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
  { value: 'contained', label: 'Centred' },
] as const satisfies readonly { value: ErpContentWidth; label: string }[];

function Group({ title, children }: { readonly title: string; readonly children: ReactNode }) {
  return (
    <div className="flex flex-col gap-1.5 px-1.5 py-1.5">
      <p className={cn(chromeText.xs, 'm-0 font-semibold tracking-wide text-ink3 uppercase')}>
        {title}
      </p>
      {children}
    </div>
  );
}

const ROW_BUTTON = cn(
  focusRing,
  RADIUS_CTRL,
  chromeText.xs,
  'inline-flex items-center gap-1.5 px-2 py-1 font-medium text-ink2 hover:bg-panel2 hover:text-ink disabled:opacity-50',
);

/**
 * The page header's view options: density, width, which chrome shows, and the
 * screen's folding sections. Every toggle applies at once and is remembered.
 */
export function ViewOptions({ registry }: { readonly registry: SectionRegistry | null }) {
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
      icon={<SlidersHorizontal aria-hidden="true" className="size-5" />}
    >
      {(close) => (
        <div className="flex w-80 max-w-[calc(100vw-2rem)] flex-col divide-y divide-edge">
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
              label="Slim header on scroll"
              checked={prefs.condenseHeader}
              onChange={(condenseHeader) => updateErpPrefs((p) => ({ ...p, condenseHeader }))}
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
                type="button"
                className={ROW_BUTTON}
                disabled={sections.length === 0}
                onClick={() => foldAll(false)}
              >
                <ChevronsUpDown aria-hidden="true" className="size-3.5" />
                Expand all
              </button>
              <button
                type="button"
                className={ROW_BUTTON}
                disabled={sections.length === 0}
                onClick={() => foldAll(true)}
              >
                <ChevronsDownUp aria-hidden="true" className="size-3.5" />
                Collapse all
              </button>
              <button
                type="button"
                className={ROW_BUTTON}
                disabled={!hasScreenChoices}
                onClick={() => updateErpPrefs((p) => withScreenPrefsReset(p, screenKey))}
              >
                <RotateCcw aria-hidden="true" className="size-3.5" />
                Reset layout
              </button>
              <button
                type="button"
                className={ROW_BUTTON}
                onClick={() => {
                  close();
                  openErpRoleAccess();
                }}
              >
                <Shield aria-hidden="true" className="size-3.5" />
                My role & access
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
