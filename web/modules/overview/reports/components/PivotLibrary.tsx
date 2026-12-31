import { useState } from 'react';
import { LibraryIcon } from 'lucide-react';
import { chromeText, cn, focusRing } from '@linearbits/sdk/ui';
import { SearchField } from '@erp/components/HubParts';
import { useMediaQuery } from '@/lib/utils/useMediaQuery';
import { type PivotEntity } from '../lib/pivotCatalog';
import { type PivotSetup, type SavedPivot } from '../lib/savedPivots';
import { ReadyPivotsMenu } from './ReadyPivotsMenu';
import { SavedPivotsMenu } from './SavedPivotsMenu';

export function PivotLibrary({
  available,
  current,
  saved,
  onChange,
  suggestedName,
}: {
  readonly available: readonly PivotEntity[];
  readonly current: PivotSetup;
  readonly saved: readonly SavedPivot[];
  readonly onChange: (change: (list: readonly SavedPivot[]) => readonly SavedPivot[]) => void;
  readonly suggestedName: string;
}) {
  const wide = useMediaQuery('(min-width: 1280px)');
  const [search, setSearch] = useState('');
  const labels = new Map(available.map((entity) => [entity.id, entity.label]));
  const heading = (
    <>
      <LibraryIcon aria-hidden="true" className="size-4 text-ink3" />
      Report library
    </>
  );
  const content = (
    <div className="flex min-w-0 flex-col gap-3 border-t border-edge p-3">
      <SearchField
        label="Search report library"
        placeholder="Find a report…"
        value={search}
        onChange={setSearch}
      />
      <section aria-label="Saved reports" className="grid min-w-0 gap-2">
        <h3 className={cn(chromeText.sm, 'font-semibold text-ink')}>Saved reports</h3>
        <SavedPivotsMenu
          current={current}
          saved={saved.filter((pivot) => labels.has(pivot.entity))}
          onChange={onChange}
          entityLabel={(id) => labels.get(id) ?? id}
          suggestedName={suggestedName}
          search={search}
        />
      </section>
      <section aria-label="Report templates" className="grid gap-2 border-t border-edge pt-3">
        <h3 className={cn(chromeText.sm, 'font-semibold text-ink')}>Templates</h3>
        <ReadyPivotsMenu available={available} current={current} search={search} />
      </section>
    </div>
  );
  return (
    <aside
      aria-label="Report library"
      className="min-w-0 rounded-[var(--radius)] border border-edge bg-panel print:hidden"
    >
      {wide ? (
        <>
          <h2
            className={cn(
              chromeText.sm,
              'flex items-center gap-2 px-3 py-3 font-semibold text-ink',
            )}
          >
            {heading}
          </h2>
          {content}
        </>
      ) : (
        <details>
          <summary
            className={cn(
              chromeText.sm,
              focusRing,
              'cursor-pointer rounded-[var(--radius)] px-3 py-3 font-semibold text-ink',
            )}
          >
            <span className="inline-flex items-center gap-2 align-middle">{heading}</span>
          </summary>
          {content}
        </details>
      )}
    </aside>
  );
}
