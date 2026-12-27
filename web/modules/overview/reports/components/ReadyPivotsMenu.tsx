import { useMemo } from 'react';
import { Link } from 'react-router-dom';
import { CheckIcon, LayoutTemplateIcon } from 'lucide-react';
import { chromeText, cn, focusRing, RADIUS_CTRL } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { ErpMenu } from '@erp/components/ErpMenu';
import type { PivotEntity } from '../lib/pivotCatalog';
import { PIVOT_PRESETS } from '../lib/pivotPresets';
import { pivotSearch, sameSetup, type PivotSetup } from '../lib/savedPivots';

/**
 * Pivots that answer a common question, for the records this person may read.
 * Each is a link: Back returns to the pivot they were on.
 */
export function ReadyPivotsMenu({
  available,
  current,
}: {
  readonly available: readonly PivotEntity[];
  readonly current: PivotSetup;
}) {
  const groups = useMemo(
    () =>
      available.flatMap((entity) => {
        const presets = PIVOT_PRESETS.filter((preset) => preset.setup.entity === entity.id);
        return presets.length > 0 ? [{ entity, presets }] : [];
      }),
    [available],
  );
  const base = erpModulePath('reports', 'pivot');
  if (groups.length === 0) return null;
  return (
    <ErpMenu
      label="Ready pivots"
      icon={<LayoutTemplateIcon aria-hidden="true" className="size-3.5" />}
      text="Ready pivots"
    >
      {(close) => (
        <div className="flex max-h-[min(28rem,70vh)] w-[min(22rem,85vw)] flex-col gap-3 overflow-y-auto">
          {groups.map(({ entity, presets }) => (
            <section key={entity.id} aria-label={entity.label}>
              <h3 className={cn(chromeText.xs, 'm-0 px-2 pb-1 font-medium text-ink3')}>
                {entity.label}
              </h3>
              <ul className="m-0 flex list-none flex-col gap-0.5 p-0">
                {presets.map((preset) => {
                  const active = sameSetup(preset.setup, current);
                  return (
                    <li key={preset.id}>
                      <Link
                        to={`${base}?${pivotSearch(preset.setup)}`}
                        onClick={close}
                        aria-current={active ? 'true' : undefined}
                        className={cn(
                          focusRing,
                          RADIUS_CTRL,
                          'flex min-w-0 flex-col px-2 py-1.5 hover:bg-[var(--eh-soft)]',
                          active && 'bg-[var(--eh-soft)]',
                        )}
                      >
                        <span className={cn(chromeText.sm, 'flex items-center gap-1 text-ink')}>
                          {active && <CheckIcon aria-hidden="true" className="size-3 shrink-0" />}
                          {preset.title}
                        </span>
                        <span className={cn(chromeText.xs, 'text-ink3')}>{preset.answers}</span>
                      </Link>
                    </li>
                  );
                })}
              </ul>
            </section>
          ))}
        </div>
      )}
    </ErpMenu>
  );
}
