import { useMemo } from 'react';
import { Link } from 'react-router-dom';
import { CheckIcon } from 'lucide-react';
import { chromeText, cn, focusRing, RADIUS_CTRL } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { matchTerms } from '@erp/kit/termSearch';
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
  search,
}: {
  readonly available: readonly PivotEntity[];
  readonly current: PivotSetup;
  readonly search: string;
}) {
  const groups = useMemo(
    () =>
      available.flatMap((entity) => {
        const matches = matchTerms(search);
        const presets = PIVOT_PRESETS.filter(
          (preset) =>
            preset.setup.entity === entity.id &&
            matches(entity.label, preset.title, preset.answers),
        );
        return presets.length > 0 ? [{ entity, presets }] : [];
      }),
    [available, search],
  );
  const base = erpModulePath('reports', 'pivot');
  if (groups.length === 0)
    return <p className={cn(chromeText.xs, 'px-2 text-ink3')}>No matching templates.</p>;
  return (
    <div className="flex max-h-[min(30rem,50vh)] min-w-0 flex-col gap-3 overflow-y-auto p-1">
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
  );
}
